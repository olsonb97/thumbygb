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
interface DeviceState { Device: string; Connected: boolean; Ready: boolean; CanDownload: boolean; Revision: number }
interface Window {
  go: { main: { App: {
    Games(): Promise<Game[]>
    Poll(): Promise<DeviceState>
    Choose(index: number, browse: boolean): Promise<FileChoice>
    Flash(revision: number, settings: FlashSettings): Promise<string>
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
const profileSettings = element("profile-settings")
const profileInputs = new Map<string, HTMLInputElement>()
const flash = element<HTMLButtonElement>("flash")
const download = element<HTMLButtonElement>("download")
const upload = element<HTMLButtonElement>("upload")
const device = element("device")
const fileLabel = element("file")
const statusLine = element("status")
let games: Game[] = []
let deviceState: DeviceState | undefined
let busy = false
let discovery: Promise<void> | undefined
let file: FileChoice | undefined

function update() {
  const game = games[picker.selectedIndex - 1]
  picker.disabled = busy || !games.length
  browse.disabled = busy || !game
  sound.disabled = busy || !game?.Sound
  grayscale.disabled = busy
  for (const input of profileInputs.values()) input.disabled = busy
  download.disabled = busy || !deviceState?.CanDownload
  upload.disabled = busy || !deviceState?.Ready
  const valid = !!file?.Name && !file.Problem
  flash.disabled = busy || !valid || !game || !deviceState?.Connected
  fileLabel.textContent = file?.Name
    ? (valid ? "✓  " : "✕  ") + file.Name
    : game ? "Choose a .gb or .gbc file." : "Select a game first."
  fileLabel.title = file?.Problem ? file.Name + "\n" + file.Problem : file?.Name ?? ""
  fileLabel.classList.toggle("valid", valid)
  fileLabel.classList.toggle("invalid", !!file?.Problem)
}

function message(text: string, error = false) {
  statusLine.textContent = text
  statusLine.classList.toggle("error", error)
}

function errorMessage(error: unknown) {
  const text = String(error)
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function poll() {
  if (busy || discovery) return
  discovery = window.go.main.App.Poll().then(state => {
    deviceState = state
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

async function perform(action: (revision: number) => Promise<string>) {
  if (busy) return
  // Keep the device the user clicked, even if an in-flight poll finishes later.
  const revision = deviceState?.Revision ?? -1
  busy = true
  message("")
  update()
  try {
    await discovery
    message(await action(revision))
  } catch (error) {
    message(errorMessage(error), true)
  } finally {
    busy = false
    deviceState = undefined
    update()
    poll()
  }
}

function showProfileSettings(game: Game | undefined) {
  profileInputs.clear()
  profileSettings.replaceChildren()
  const sliders = game?.Sliders ?? []
  profileSettings.hidden = !sliders.length
  if (!sliders.length) return
  const heading = document.createElement("h2")
  heading.textContent = "Game settings"
  profileSettings.append(heading)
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
    profileSettings.append(row)
    profileInputs.set(slider.ID, input)
  }
}

function choose(rebrowse: boolean) {
  if (!rebrowse) file = undefined
  const index = picker.selectedIndex - 1
  if (index < 0) { update(); message(""); return }
  void perform(async () => {
    const choice = await window.go.main.App.Choose(index, rebrowse)
    if (choice.Name) file = choice
    return ""
  })
}

window.addEventListener("DOMContentLoaded", async () => {
  try {
    const api = window.go.main.App
    window.runtime.EventsOn("progress", value => { if (busy) message(value) })
    games = await api.Games()
    games.forEach((game, i) => picker.add(new Option(game.Label, String(i))))
    picker.onchange = () => {
      const game = games[picker.selectedIndex - 1]
      if (!game?.Sound) sound.checked = false
      showProfileSettings(game)
      choose(false)
    }
    browse.onclick = () => choose(true)
    flash.onclick = () => {
      const settings: FlashSettings = {
        Firmware: { Sound: sound.checked && !sound.disabled, TemporalGray: grayscale.value === "temporal" },
        Profile: Object.fromEntries(Array.from(profileInputs, ([id, input]) => [id, input.valueAsNumber])),
      }
      void perform(revision => api.Flash(revision, settings))
    }
    upload.onclick = () => perform(revision => api.Upload(revision))
    download.onclick = () => perform(revision => api.Download(revision))
    update()
    poll()
    setInterval(poll, 3000)
  } catch (error) {
    message("Could not start the companion. " + String(error), true)
  }
})
