interface Game { Label: string; Sound: boolean }
interface FileChoice { Name: string; Problem: string }
interface DeviceState { Device: string; Connected: boolean; Ready: boolean; CanDownload: boolean; Revision: number }
interface Window {
  go: { main: { App: {
    Games(): Promise<Game[]>
    Poll(): Promise<DeviceState>
    Choose(index: number, browse: boolean): Promise<FileChoice>
    Flash(revision: number, zoom: number, sound: boolean): Promise<string>
    Download(revision: number): Promise<string>
    Upload(revision: number): Promise<string>
  } } }
  runtime: { EventsOn(event: string, handler: (value: string) => void): void }
}

const element = <T extends HTMLElement>(id: string) => document.getElementById(id) as T
const picker = element<HTMLSelectElement>("game")
const browse = element<HTMLButtonElement>("browse")
const sound = element<HTMLInputElement>("sound")
const zoom = element<HTMLInputElement>("zoom")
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
  zoom.disabled = busy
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
    picker.onchange = () => { sound.checked = false; choose(false) }
    browse.onclick = () => choose(true)
    zoom.oninput = () => {
      const value = zoom.valueAsNumber * 10
      element("percent").textContent = value === 100 ? "100% (integer)" : value === 0 ? "0% (original)" : value + "%"
    }
    flash.onclick = () => perform(revision => api.Flash(revision, zoom.valueAsNumber, sound.checked))
    upload.onclick = () => perform(revision => api.Upload(revision))
    download.onclick = () => perform(revision => api.Download(revision))
    update()
    poll()
    setInterval(poll, 3000)
  } catch (error) {
    message("Could not start the companion. " + String(error), true)
  }
})
