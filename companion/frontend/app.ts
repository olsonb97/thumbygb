interface Slider {
  ID: string; Label: string; Unit: string
  Min: number; Max: number; Step: number; Default: number
  MinLabel: string; MaxLabel: string
}
interface Game {
  ID: number; Title: string; Language: string; Digest: string; ROMBytes: number
  Sliders: Slider[] | null; Changes: string[] | null; Sound: boolean
}
interface FlashSettings {
  Firmware: { Sound: boolean; TemporalGray: boolean }
  Profile: Record<string, number>
}
interface FileChoice { Name: string; Problem: string; GameID: number | null }
interface DeviceState {
  Device: string; Firmware: string; Detail: string
  Online: boolean; Connected: boolean; Ready: boolean; CanDownload: boolean; CanBackup: boolean; CanRestore: boolean; Revision: number
}
interface Window {
  go: { main: { App: {
    Games(): Promise<Game[]>
    Poll(): Promise<DeviceState>
    Choose(): Promise<FileChoice>
    Flash(revision: number, settings: FlashSettings): Promise<string>
    BackupFirmware(revision: number): Promise<string>
    RestoreFirmware(revision: number): Promise<string>
    Download(revision: number): Promise<string>
    Upload(revision: number): Promise<string>
  } } }
  runtime: {
    EventsOn(event: string, handler: (value: string) => void): void
    ClipboardSetText(text: string): Promise<boolean>
  }
}

const element = <T extends HTMLElement>(id: string) => document.getElementById(id) as T
const browse = element<HTMLButtonElement>("browse")
const sound = element<HTMLInputElement>("sound")
const grayscale = element<HTMLSelectElement>("grayscale")
const profileFields = element("profile-fields")
const profileSettings = element("profile-settings")
const supportedGames = element("supported-games")
const profileInputs = new Map<string, HTMLInputElement>()
const flash = element<HTMLButtonElement>("flash")
const backup = element<HTMLButtonElement>("backup-firmware")
const restore = element<HTMLButtonElement>("restore-firmware")
const firmwareStatus = element("firmware-status")
const download = element<HTMLButtonElement>("download")
const upload = element<HTMLButtonElement>("upload")
const device = element("device")
const connection = element("connection")
const deviceDetail = element("device-detail")
const fileLabel = element("file")
const fileProblem = element("file-problem")
const flashStatus = element("status")
const saveState = element("save-state")
const saveStatus = element("save-status")
let games: Game[] = []
let deviceState: DeviceState | undefined
let activeStatus: HTMLElement | undefined
let discovery: Promise<void> | undefined
let file: FileChoice | undefined
let game: Game | undefined
let soundPreference = sound.checked

function update() {
  const busy = !!activeStatus
  browse.disabled = busy || !games.length
  sound.disabled = busy || game?.Sound === false
  grayscale.disabled = busy
  for (const input of profileInputs.values()) input.disabled = busy
  download.disabled = busy || !deviceState?.CanDownload
  upload.disabled = busy || !deviceState?.Ready
  const valid = !!game
  backup.disabled = busy || !deviceState?.CanBackup
  restore.disabled = busy || !deviceState?.CanRestore
  flash.disabled = busy || !valid || !deviceState?.Connected
  fileLabel.textContent = game ? `✓  ${game.Title} · ${game.Language}` : file ? `✕  ${file.Name}` : "No file selected"
  fileLabel.title = file?.Name ?? ""
  fileProblem.textContent = file?.Problem ? errorMessage(file.Problem) : ""
  saveState.textContent = deviceState?.Ready && !deviceState.CanDownload ? "No save on this Thumby." : ""
  fileLabel.classList.toggle("valid", valid)
  fileLabel.classList.toggle("invalid", !!file?.Problem)
}

function message(target: HTMLElement, text: string, error = false) {
  target.textContent = text
  target.scrollTop = 0
  target.classList.toggle("error", error)
}

function clearResults(keepErrors = false) {
  for (const target of [flashStatus, firmwareStatus, saveStatus]) {
    if (!keepErrors || !target.classList.contains("error")) message(target, "")
  }
}

function errorMessage(error: unknown) {
  const text = String(error)
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function poll() {
  if (activeStatus || discovery) return
  discovery = window.go.main.App.Poll().then(state => {
    if (!activeStatus && deviceState && deviceState.Revision !== state.Revision) clearResults(true)
    deviceState = state
    connection.textContent = state.Online ? "Online" : "Offline"
    connection.dataset.online = String(state.Online)
    device.textContent = state.Device
    device.dataset.firmware = state.Firmware
    deviceDetail.textContent = state.Detail
    device.classList.remove("error")
  }).catch(error => {
    if (!activeStatus && deviceState) clearResults(true)
    deviceState = undefined
    connection.textContent = "Offline"
    connection.dataset.online = "false"
    device.textContent = errorMessage(error)
    device.dataset.firmware = ""
    deviceDetail.textContent = ""
    device.classList.add("error")
  }).finally(() => {
    discovery = undefined
    update()
  })
}

async function perform(status: HTMLElement, action: (revision: number) => Promise<string>) {
  if (activeStatus) return
  // Keep the device the user clicked, even if an in-flight poll finishes later.
  const revision = deviceState?.Revision ?? -1
  activeStatus = status
  clearResults()
  update()
  try {
    await discovery
    message(status, await action(revision))
  } catch (error) {
    message(status, errorMessage(error), true)
  } finally {
    activeStatus = undefined
    deviceState = undefined
    update()
    poll()
  }
}

function showProfileSettings() {
  profileInputs.clear()
  profileFields.replaceChildren()
  const sliders = game?.Sliders ?? []
  profileSettings.hidden = !sliders.length
  for (const slider of sliders) {
    const row = document.createElement("div")
    row.className = "setting-row"
    const label = document.createElement("label")
    const input = document.createElement("input")
    const output = document.createElement("output")
    input.id = "profile-" + slider.ID
    input.type = "range"
    input.min = String(slider.Min)
    input.max = String(slider.Max)
    input.step = String(slider.Step)
    input.value = String(slider.Default)
    const steps = (slider.Max - slider.Min) / slider.Step
    if (steps > 0 && steps <= 20) {
      const ticks = document.createElement("datalist")
      ticks.id = input.id + "-ticks"
      for (let i = 0; i <= steps; i++) {
        const option = document.createElement("option")
        option.value = String(slider.Min + i * slider.Step)
        ticks.append(option)
      }
      input.setAttribute("list", ticks.id)
      row.append(ticks)
    }
    label.htmlFor = input.id
    label.textContent = slider.Label
    output.htmlFor.add(input.id)
    const showValue = () => {
      const value = input.valueAsNumber
      const endpoint = value === slider.Min ? slider.MinLabel : value === slider.Max ? slider.MaxLabel : ""
      output.value = endpoint || String(value) + slider.Unit
    }
    input.oninput = () => { showValue(); message(flashStatus, "") }
    showValue()
    row.append(label, output, input)
    profileFields.append(row)
    profileInputs.set(slider.ID, input)
  }
}

function showSupportedGames() {
  for (const profile of games) {
    const entry = document.createElement("details")
    const title = document.createElement("summary")
    title.textContent = profile.Title
    const body = document.createElement("div")
    body.className = "game-profile"
    const version = document.createElement("p")
    const size = profile.ROMBytes % 1048576 === 0 ? `${profile.ROMBytes / 1048576} MiB` : `${profile.ROMBytes / 1024} KiB`
    version.textContent = `${profile.Language} ROM · ${size}`
    const changes = document.createElement("ul")
    for (const text of profile.Changes ?? []) {
      const item = document.createElement("li")
      item.textContent = text
      changes.append(item)
    }
    const label = document.createElement("p")
    label.textContent = "Expected SHA-256"
    const digest = document.createElement("code")
    digest.textContent = profile.Digest
    const copy = document.createElement("button")
    copy.textContent = "Copy hash"
    copy.onclick = async () => {
      try {
        copy.textContent = await window.runtime.ClipboardSetText(profile.Digest) ? "Copied" : "Copy failed"
      } catch {
        copy.textContent = "Copy failed"
      }
    }
    body.append(version, changes, label, digest, copy)
    entry.append(title, body)
    supportedGames.append(entry)
  }
}

window.addEventListener("DOMContentLoaded", async () => {
  try {
    const api = window.go.main.App
    window.runtime.EventsOn("progress", value => {
      if (activeStatus) message(activeStatus, value)
    })
    window.runtime.EventsOn("selection-invalid", problem => {
      if (!file) return
      file = { Name: file.Name, Problem: problem, GameID: null }
      game = undefined
      sound.checked = soundPreference
      showProfileSettings()
      update()
    })
    games = await api.Games()
    showSupportedGames()
    sound.onchange = () => { soundPreference = sound.checked; message(flashStatus, "") }
    grayscale.onchange = () => message(flashStatus, "")
    browse.onclick = () => perform(flashStatus, async () => {
      const choice = await api.Choose()
      if (!choice.Name) return ""
      file = choice
      const selected = games.find(profile => profile.ID === choice.GameID)
      if (selected !== game) {
        game = selected
        sound.checked = game?.Sound === false ? false : soundPreference
        showProfileSettings()
      }
      return ""
    })
    backup.onclick = () => perform(firmwareStatus, revision => api.BackupFirmware(revision))
    restore.onclick = () => perform(firmwareStatus, revision => api.RestoreFirmware(revision))
    flash.onclick = () => {
      const settings: FlashSettings = {
        Firmware: { Sound: sound.checked, TemporalGray: grayscale.value === "temporal" },
        Profile: Object.fromEntries(Array.from(profileInputs, ([id, input]) => [id, input.valueAsNumber])),
      }
      void perform(flashStatus, revision => api.Flash(revision, settings))
    }
    upload.onclick = () => perform(saveStatus, revision => api.Upload(revision))
    download.onclick = () => perform(saveStatus, revision => api.Download(revision))
    update()
    poll()
    setInterval(poll, 3000)
  } catch (error) {
    message(flashStatus, "Could not start the companion. " + String(error), true)
  }
})
