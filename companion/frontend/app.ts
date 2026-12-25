interface Slider {
  ID: string; Label: string; Unit: string
  Min: number; Max: number; Step: number; Default: number
  MinLabel: string; MaxLabel: string
}
interface Game { Label: string; Sound: boolean; Sliders: Slider[] | null }
interface FlashSettings {
  Firmware: { Sound: boolean; TemporalGray: boolean }
  Profile: Record<string, number>
}
interface FileChoice { Name: string; Problem: string }
interface DeviceState { Device: string; Connected: boolean; Ready: boolean; CanDownload: boolean; Stock: boolean; Revision: number }
interface Window {
  go: { main: { App: {
    Games(): Promise<Game[]>
    Poll(): Promise<DeviceState>
    Choose(index: number, browse: boolean): Promise<FileChoice>
    Flash(revision: number, settings: FlashSettings, backupStock: boolean): Promise<string>
    Download(revision: number): Promise<string>
    Upload(revision: number): Promise<string>
  } } }
  runtime: { EventsOn(event: string, handler: (value: string) => void): void }
}

const element = <T extends HTMLElement>(id: string) => document.getElementById(id) as T
const picker = element<HTMLSelectElement>("game")
const browse = element<HTMLButtonElement>("browse")
const sound = element<HTMLInputElement>("sound")
const grayscale = element<HTMLSelectElement>("grayscale")
const profileFields = element("profile-fields")
const profileInputs = new Map<string, HTMLInputElement>()
const flash = element<HTMLButtonElement>("flash")
const backupChoice = element("stock-backup-choice")
const backup = element<HTMLInputElement>("stock-backup")
const download = element<HTMLButtonElement>("download")
const upload = element<HTMLButtonElement>("upload")
const device = element("device")
const fileLabel = element("file")
const fileProblem = element("file-problem")
const flashStatus = element("status")
const saveState = element("save-state")
const saveStatus = element("save-status")
let games: Game[] = []
let deviceState: DeviceState | undefined
let stockRevision: number | undefined
let activeStatus: HTMLElement | undefined
let discovery: Promise<void> | undefined
let file: FileChoice | undefined

function update() {
  const busy = !!activeStatus
  const game = games[picker.selectedIndex - 1]
  picker.disabled = busy || !games.length
  browse.disabled = busy || !game
  sound.disabled = busy || !game?.Sound
  grayscale.disabled = busy
  for (const input of profileInputs.values()) input.disabled = busy
  download.disabled = busy || !deviceState?.CanDownload
  upload.disabled = busy || !deviceState?.Ready
  const valid = !!file?.Name && !file.Problem
  const stock = !!deviceState?.Stock
  backupChoice.hidden = !stock
  backup.disabled = busy
  flash.textContent = stock && backup.checked ? "Back up and flash" : "Flash to Thumby"
  flash.disabled = busy || !valid || !game || !deviceState?.Connected
  fileLabel.textContent = file?.Name
    ? (valid ? "✓  " : "✕  ") + file.Name
    : "No file selected"
  fileLabel.title = file?.Name ?? ""
  fileProblem.textContent = file?.Problem ?? ""
  saveState.textContent = deviceState?.Ready && !deviceState.CanDownload ? "No save on this Thumby." : ""
  device.classList.toggle("connected", !!deviceState?.Connected)
  fileLabel.classList.toggle("valid", valid)
  fileLabel.classList.toggle("invalid", !!file?.Problem)
}

function message(target: HTMLElement, text: string, error = false) {
  target.textContent = text
  target.classList.toggle("error", error)
}

function errorMessage(error: unknown) {
  const text = String(error)
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function poll() {
  if (activeStatus || discovery) return
  discovery = window.go.main.App.Poll().then(state => {
    deviceState = state
    if (state.Stock && state.Revision !== stockRevision) backup.checked = true
    stockRevision = state.Stock ? state.Revision : undefined
    device.textContent = state.Device
    device.classList.remove("error")
  }).catch(error => {
    deviceState = undefined
    device.textContent = errorMessage(error)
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
  message(status, "")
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

function showProfileSettings(game: Game | undefined) {
  profileInputs.clear()
  profileFields.replaceChildren()
  const sliders = game?.Sliders ?? []
  if (!sliders.length) {
    const note = document.createElement("p")
    note.className = "status"
    note.textContent = game ? "No settings for this profile." : "Choose a game to see its settings."
    profileFields.append(note)
  }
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
    label.htmlFor = input.id
    label.textContent = slider.Label
    output.htmlFor.add(input.id)
    const showValue = () => {
      const value = input.valueAsNumber
      const endpoint = value === slider.Min ? slider.MinLabel : value === slider.Max ? slider.MaxLabel : ""
      output.value = endpoint || String(value) + slider.Unit
    }
    input.oninput = showValue
    showValue()
    row.append(label, output, input)
    profileFields.append(row)
    profileInputs.set(slider.ID, input)
  }
}

function choose(rebrowse: boolean) {
  if (!rebrowse) file = undefined
  const index = picker.selectedIndex - 1
  if (index < 0) { update(); message(flashStatus, ""); return }
  void perform(flashStatus, async () => {
    const choice = await window.go.main.App.Choose(index, rebrowse)
    if (choice.Name) file = choice
    return ""
  })
}

window.addEventListener("DOMContentLoaded", async () => {
  try {
    const api = window.go.main.App
    window.runtime.EventsOn("progress", value => {
      if (activeStatus) message(activeStatus, value)
    })
    games = await api.Games()
    games.forEach((game, i) => picker.add(new Option(game.Label, String(i))))
    showProfileSettings(undefined)
    picker.onchange = () => {
      const game = games[picker.selectedIndex - 1]
      if (!game?.Sound) sound.checked = false
      showProfileSettings(game)
      choose(false)
    }
    browse.onclick = () => choose(true)
    backup.onchange = update
    flash.onclick = () => {
      const settings: FlashSettings = {
        Firmware: { Sound: sound.checked && !sound.disabled, TemporalGray: grayscale.value === "temporal" },
        Profile: Object.fromEntries(Array.from(profileInputs, ([id, input]) => [id, input.valueAsNumber])),
      }
      const backupStock = !!deviceState?.Stock && backup.checked
      void perform(flashStatus, revision => api.Flash(revision, settings, backupStock))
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
