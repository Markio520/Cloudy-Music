package app

import "strings"

// automationActionInfo is one of the app commands automationAction (and
// the socket's play_files) carries out, as the MCP server reads them from
// hello: a command added here works through an MCP server built before
// it, so the server is not rebuilt for each new command.
type automationActionInfo struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

// automationActions lists every command, with what it takes and what it
// does outside the window. TestAutomationActionsListed keeps it in step
// with automationAction.
var automationActions = []automationActionInfo{
	{"navigate", "Open a page from app.pages, with query for search or a local playlist id for playlist (-1 for favorites)"},
	{"back", "Go back a page"},
	{"forward", "Go forward a page"},
	{"open_settings", "Open Settings"},
	{"open_sources", "Open source management in Settings"},
	{"close_settings", "Close Settings"},
	{"open_now_playing", "Open Now Playing (needs a loaded track)"},
	{"close_now_playing", "Close Now Playing"},
	{"open_queue", "Open Now Playing on its queue (needs a loaded track)"},
	{"open_song_recognition", "Open the 听歌识曲 dialog (Windows only). Its 开始识曲 button records the system audio (or the microphone, as its segments say) for up to 15 s and sends fingerprints to NetEase: press it only when the user asked"},
	{"close_song_recognition", "Close the 听歌识曲 dialog, cancelling a recognition under way"},
	{"open_mini", "Switch to the mini player: puts a window on the desktop"},
	{"close_mini", "Leave the mini player for the main window"},
	{"set_desktop_lyrics", "Turn the desktop lyrics on or off (enabled); on puts a window on the desktop"},
	{"play_files", "Play local audio files (paths, absolute): makes sound, and on the user's Cloudy replaces its queue"},
	{"play_queue_item", "Play the queue entry at index (of app_state.queue): makes sound"},
	{"search", "Search configured sources by query (optional args.limit, 1-30) without changing the UI. Returns app_state.search_results"},
	{"play_song", "Play a search result by args.id (exact ID string) or integer id. Makes sound and updates local listening history"},
	{"pause", "Pause"},
	{"resume", "Resume: makes sound"},
	{"next", "Next track: makes sound and, on the user's Cloudy, counts in their listening history"},
	{"previous", "Previous track: makes sound"},
	{"set_liked", "Set the current track's local favorite when can_like. Pass enabled and args.id (exact app_state.track.id string) or integer id. Poll app_state.liked after the local write"},
	{"set_play_mode", "Set app_state.play_mode to args.mode: order, loop (repeat all), one (repeat current) or shuffle"},
	{"seek", "Seek the current track to position_ms"},
	{"set_volume", "Set the volume (volume, 0 to 1)"},
	{"show", "Show a window (window: main, mini or lyrics), behind what the user works in unless focus"},
	{"hide", "Hide a window to the tray"},
	{"minimize", "Minimize a window"},
	{"restore", "Restore a window, without focus unless focus"},
	{"resize", "Resize a window's content to width × height DIPs"},
}

// Use the same restrictions for hello and direct requests from older clients.
func automationActionAvailable(name string) bool {
	switch name {
	case "hello", "state", "quit", "capture", "ui":
		return true // Protocol operations, separate from the advertised commands.
	case "open_song_recognition", "close_song_recognition":
		return false
	}
	for _, action := range automationActions {
		if action.Name == name {
			return true
		}
	}
	return false
}

func availableAutomationActions() []automationActionInfo {
	actions := make([]automationActionInfo, 0, len(automationActions))
	for _, action := range automationActions {
		if !automationActionAvailable(action.Name) {
			continue
		}

		actions = append(actions, action)
	}
	return actions
}

// automationActionNames is the command names, for an error naming them.
func automationActionNames() string {
	actions := availableAutomationActions()
	names := make([]string, len(actions))
	for i, a := range actions {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// automationPageNames is the pages navigate opens, without the gaps.
func automationPageNames() []string {
	var names []string
	for _, p := range automationPages {
		if p != "" {
			names = append(names, p)
		}
	}
	return names
}
