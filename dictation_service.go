package main

import (
	"encoding/json"
	"fmt"
	"github.com/izll/agent-session-manager-desktop/dictation"
	"sync"
)

// PtyTextHandler implements dictation.PopupTextHandler
// It writes recognized text directly to the PTY for minimal latency.
// In streaming mode, interim results are shown in a UI overlay instead of the PTY,
// and only final results are written to the PTY (avoiding correction-related over-deletion).
type PtyTextHandler struct {
	mu         sync.Mutex
	sessionID  string
	windowIdx  int
	termServer *TerminalServer
}

func (h *PtyTextHandler) AppendText(text string) {
	h.mu.Lock()
	sid := h.sessionID
	wIdx := h.windowIdx
	ts := h.termServer
	h.mu.Unlock()

	fmt.Printf("[Dictation] PtyTextHandler.AppendText: %d chars (sid=%s, wIdx=%d)\n", len([]rune(text)), sid, wIdx)

	if sid == "" || ts == nil {
		return
	}

	ts.WriteToTerminal(sid, wIdx, text)
}

func (h *PtyTextHandler) DeleteChars(count int) {
	h.mu.Lock()
	sid := h.sessionID
	wIdx := h.windowIdx
	ts := h.termServer
	h.mu.Unlock()

	if sid == "" || ts == nil || count <= 0 {
		return
	}

	ts.SendBackspace(sid, wIdx, count)
}

func (h *PtyTextHandler) GetText() string {
	return ""
}

func (h *PtyTextHandler) SetText(text string) {
	// Not applicable for PTY mode
}

func (h *PtyTextHandler) SetActiveSession(sessionID string, windowIdx int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sessionID = sessionID
	h.windowIdx = windowIdx
}

// BufferTextHandler implements dictation.PopupTextHandler
// It accumulates recognized text in a buffer for review/edit before sending.
type BufferTextHandler struct {
	mu           sync.Mutex
	text         string
	onTextChange func(string)
}

func (h *BufferTextHandler) AppendText(text string) {
	fmt.Printf("[Buffer] AppendText: %d chars\n", len([]rune(text)))
	h.mu.Lock()
	h.text += text
	t := h.text
	cb := h.onTextChange
	h.mu.Unlock()
	if cb != nil {
		cb(t)
	}
}

func (h *BufferTextHandler) DeleteChars(count int) {
	h.mu.Lock()
	runes := []rune(h.text)
	if count > 0 && len(runes) >= count {
		runes = runes[:len(runes)-count]
		h.text = string(runes)
	}
	t := h.text
	cb := h.onTextChange
	h.mu.Unlock()
	if cb != nil {
		cb(t)
	}
}

func (h *BufferTextHandler) GetText() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.text
}

func (h *BufferTextHandler) SetText(text string) {
	h.mu.Lock()
	h.text = text
	cb := h.onTextChange
	h.mu.Unlock()
	if cb != nil {
		cb(text)
	}
}

// FieldTextHandler implements dictation.PopupTextHandler
// It emits Wails events so the frontend can insert text into focused form fields.
type FieldTextHandler struct {
	mu            sync.RWMutex
	onAppendText  func(string)
	onDeleteChars func(int)
}

func (h *FieldTextHandler) AppendText(text string) {
	h.mu.RLock()
	callback := h.onAppendText
	h.mu.RUnlock()
	fmt.Printf("[Dictation] FieldTextHandler.AppendText: %d chars (callback=%v)\n", len([]rune(text)), callback != nil)
	if callback != nil {
		callback(text)
	}
}

func (h *FieldTextHandler) DeleteChars(count int) {
	h.mu.RLock()
	callback := h.onDeleteChars
	h.mu.RUnlock()
	if callback != nil && count > 0 {
		callback(count)
	}
}

func (h *FieldTextHandler) GetText() string {
	return ""
}

func (h *FieldTextHandler) SetText(text string) {
	// Not applicable for field mode
}

// DictationService wraps the dictation package for Wails binding
type DictationService struct {
	app               *dictation.AppService
	mu                sync.Mutex
	callbacksMu       sync.RWMutex
	voiceMu           sync.Mutex
	onStateChange     func(bool)
	onText            func(string)
	onError           func(string, string)
	onVoiceLevel      func(float64)
	onInterimText     func(string)
	onBufferText      func(string)
	initialized       bool
	ptyHandler        *PtyTextHandler
	bufferHandler     *BufferTextHandler
	fieldHandler      *FieldTextHandler
	currentTarget     string // "terminal" or "field"
	currentVoiceLevel float64
}

// DictationSettings represents the settings exposed to the frontend
type DictationSettings struct {
	Enabled                   bool    `json:"enabled"`
	GoogleAPIKey              string  `json:"googleApiKey"`
	Language                  string  `json:"language"`
	Mode                      string  `json:"mode"` // "free", "api", "streaming"
	HotkeyCtrl                bool    `json:"hotkeyCtrl"`
	HotkeyAlt                 bool    `json:"hotkeyAlt"`
	HotkeyShift               bool    `json:"hotkeyShift"`
	HotkeyKey                 string  `json:"hotkeyKey"`
	MuteOutputDuringRecording bool    `json:"muteOutputDuringRecording"`
	AutoStopOnSilence         bool    `json:"autoStopOnSilence"`
	SilenceThreshold          float64 `json:"silenceThreshold"`
	SilenceDuration           float64 `json:"silenceDuration"`
	EnableLogging             bool    `json:"enableLogging"`
	EnableDebugLogging        bool    `json:"enableDebugLogging"`
	InputDevice               string  `json:"inputDevice"`
	BufferMode                bool    `json:"bufferMode"`
	BufferCloseOnSend         bool    `json:"bufferCloseOnSend"`
}

// InputDevice represents an audio input device
type InputDevice struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	IsDefault   bool   `json:"isDefault"`
}

// DictationStatus represents the current dictation state
type DictationStatus struct {
	IsListening bool    `json:"isListening"`
	VoiceLevel  float64 `json:"voiceLevel"`
	IsUploading bool    `json:"isUploading"`
}

// NewDictationService creates a new dictation service
func NewDictationService() *DictationService {
	return &DictationService{
		ptyHandler:    &PtyTextHandler{},
		bufferHandler: &BufferTextHandler{},
		fieldHandler:  &FieldTextHandler{},
		currentTarget: "terminal",
	}
}

// Initialize initializes the dictation service
func (d *DictationService) Initialize() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.initialized {
		return nil
	}

	app := dictation.NewAppService()
	d.app = app

	// Set callbacks
	d.app.SetStateChangeCallback(func(listening bool) {
		if callback := d.stateChangeCallback(); callback != nil {
			callback(listening)
		}
	})

	d.app.SetErrorCallback(func(title, message string) {
		if callback := d.errorCallback(); callback != nil {
			callback(title, message)
		}
	})

	d.app.SetVoiceLevelCallback(func(level float64) {
		d.voiceMu.Lock()
		d.currentVoiceLevel = level
		d.voiceMu.Unlock()
		if callback := d.voiceLevelCallback(); callback != nil {
			callback(level)
		}
	})

	d.app.SetInterimTextCallback(func(text string) {
		if callback := d.interimTextCallback(); callback != nil {
			callback(text)
		}
	})

	// Set buffer handler callback
	d.setBufferTextChangeCallback(func(text string) {
		if callback := d.bufferTextCallback(); callback != nil {
			callback(text)
		}
	})

	// Apply handler based on buffer mode setting
	settings := d.app.GetSettings()
	d.applyBufferMode(settings.Mode, settings.BufferMode)

	d.initialized = true
	return nil
}

// ToggleDictation toggles the listening state
func (d *DictationService) ToggleDictation() (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Auto-initialize if needed
	if d.app == nil {
		app := dictation.NewAppService()
		d.app = app

		// Set callbacks
		d.app.SetStateChangeCallback(func(listening bool) {
			if callback := d.stateChangeCallback(); callback != nil {
				callback(listening)
			}
		})

		d.app.SetErrorCallback(func(title, message string) {
			if callback := d.errorCallback(); callback != nil {
				callback(title, message)
			}
		})

		d.app.SetVoiceLevelCallback(func(level float64) {
			if callback := d.voiceLevelCallback(); callback != nil {
				callback(level)
			}
		})

		d.app.SetInterimTextCallback(func(text string) {
			if callback := d.interimTextCallback(); callback != nil {
				callback(text)
			}
		})

		// Set buffer handler callback
		d.setBufferTextChangeCallback(func(text string) {
			if callback := d.bufferTextCallback(); callback != nil {
				callback(text)
			}
		})

		// Apply handler based on current target and buffer mode setting
		fmt.Printf("[Dictation] ToggleDictation auto-init: currentTarget=%q\n", d.currentTarget)
		settings := d.app.GetSettings()
		if d.currentTarget == "field" {
			d.applyFieldMode(settings.Mode, settings.BufferMode)
		} else {
			d.applyBufferMode(settings.Mode, settings.BufferMode)
		}

		d.initialized = true
	}

	// The buffer setting may have changed since the target was set.
	fmt.Printf("[Dictation] ToggleDictation pre-toggle: currentTarget=%q\n", d.currentTarget)
	settings := d.app.GetSettings()
	if d.currentTarget == "field" {
		d.applyFieldMode(settings.Mode, settings.BufferMode)
	} else {
		d.applyBufferMode(settings.Mode, settings.BufferMode)
	}

	// Clear buffer when starting a new recording
	if !d.app.IsListening() {
		d.bufferHandler.SetText("")
	}

	err := d.app.ToggleListening()
	if err != nil {
		return false, err
	}
	return d.app.IsListening(), nil
}

// IsListening returns whether the service is currently listening
// GetDictationProblems returns anything that stopped dictation setting itself
// up properly — most usefully a missing xdotool or ydotool, without which
// speech is recognised and nothing is typed.
//
// The dictation package has collected these since it was written; nothing ever
// asked for them, so the one failure a user cannot diagnose from the outside
// was also the one nothing reported.
func (d *DictationService) GetDictationProblems() []string {
	// Read the pointer under the lock, then release it before touching what it
	// points at. Initialize holds this same lock for the whole of
	// NewAppService — which starts the audio subsystem and probes for input
	// tools, and takes long enough to be visible — so a caller that kept the
	// lock while reading would wait for all of it. That is what made opening
	// the Dictation tab appear to freeze the app.
	d.mu.Lock()
	app := d.app
	d.mu.Unlock()

	// An empty slice, never nil. A nil slice crosses the bridge as JSON null,
	// and the caller reads .length off it — which throws during render, and a
	// component that throws while rendering stops updating: hover still worked
	// (that is CSS) while nothing responded to a click.
	if app == nil {
		return []string{}
	}
	if problems := app.GetInitErrors(); problems != nil {
		return problems
	}
	return []string{}
}

func (d *DictationService) IsListening() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.app == nil {
		return false
	}

	return d.app.IsListening()
}

// GetDictationSettings returns the current dictation settings
func (d *DictationService) GetDictationSettings() (*DictationSettings, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Create temp app just to load settings if not initialized
	if d.app == nil {
		tempApp := dictation.NewAppService()
		settings := tempApp.GetSettings()
		return &DictationSettings{
			Enabled:                   settings.Enabled,
			GoogleAPIKey:              settings.GoogleAPIKey,
			Language:                  settings.Language,
			Mode:                      settings.Mode,
			HotkeyCtrl:                settings.HotkeyCtrl,
			HotkeyAlt:                 settings.HotkeyAlt,
			HotkeyShift:               settings.HotkeyShift,
			HotkeyKey:                 settings.HotkeyKey,
			MuteOutputDuringRecording: settings.MuteOutputDuringRecording,
			AutoStopOnSilence:         settings.AutoStopOnSilence,
			SilenceThreshold:          settings.SilenceThreshold,
			SilenceDuration:           settings.SilenceDuration,
			EnableLogging:             settings.EnableLogging,
			EnableDebugLogging:        settings.EnableDebugLogging,
			InputDevice:               settings.PulseAudioSource,
			BufferMode:                settings.BufferMode,
			BufferCloseOnSend:         settings.BufferCloseOnSend,
		}, nil
	}

	settings := d.app.GetSettings()
	return &DictationSettings{
		Enabled:                   settings.Enabled,
		GoogleAPIKey:              settings.GoogleAPIKey,
		Language:                  settings.Language,
		Mode:                      settings.Mode,
		HotkeyCtrl:                settings.HotkeyCtrl,
		HotkeyAlt:                 settings.HotkeyAlt,
		HotkeyShift:               settings.HotkeyShift,
		HotkeyKey:                 settings.HotkeyKey,
		MuteOutputDuringRecording: settings.MuteOutputDuringRecording,
		AutoStopOnSilence:         settings.AutoStopOnSilence,
		SilenceThreshold:          settings.SilenceThreshold,
		SilenceDuration:           settings.SilenceDuration,
		EnableLogging:             settings.EnableLogging,
		EnableDebugLogging:        settings.EnableDebugLogging,
		InputDevice:               settings.PulseAudioSource,
		BufferMode:                settings.BufferMode,
		BufferCloseOnSend:         settings.BufferCloseOnSend,
	}, nil
}

// SetDictationSettings updates the dictation settings
func (d *DictationService) SetDictationSettings(settingsJSON string) error {
	var newSettings DictationSettings
	if err := json.Unmarshal([]byte(settingsJSON), &newSettings); err != nil {
		return fmt.Errorf("failed to parse settings: %w", err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.app == nil {
		// Initialize if needed
		d.app = dictation.NewAppService()
		d.initialized = true
	}

	// Get current settings and update
	settings := d.app.GetSettings()
	settings.Enabled = newSettings.Enabled
	settings.GoogleAPIKey = newSettings.GoogleAPIKey
	settings.Language = newSettings.Language
	settings.Mode = newSettings.Mode
	settings.HotkeyCtrl = newSettings.HotkeyCtrl
	settings.HotkeyAlt = newSettings.HotkeyAlt
	settings.HotkeyShift = newSettings.HotkeyShift
	settings.HotkeyKey = newSettings.HotkeyKey
	settings.MuteOutputDuringRecording = newSettings.MuteOutputDuringRecording
	settings.AutoStopOnSilence = newSettings.AutoStopOnSilence
	settings.SilenceThreshold = newSettings.SilenceThreshold
	settings.SilenceDuration = newSettings.SilenceDuration
	settings.EnableLogging = newSettings.EnableLogging
	settings.EnableDebugLogging = newSettings.EnableDebugLogging
	settings.PulseAudioSource = newSettings.InputDevice
	settings.BufferMode = newSettings.BufferMode
	settings.BufferCloseOnSend = newSettings.BufferCloseOnSend

	// Apply logging settings
	dictation.ApplyLoggingSettings(settings.EnableLogging, settings.EnableDebugLogging)

	// Switch handler based on buffer mode
	d.applyBufferMode(settings.Mode, settings.BufferMode)

	// Save settings
	return d.app.SaveSettings(settings)
}

// GetAvailableLanguages returns the list of available languages
func (d *DictationService) GetAvailableLanguages() []map[string]string {
	return []map[string]string{
		{"code": "hu", "name": "Magyar"},
		{"code": "en", "name": "English"},
		{"code": "de", "name": "Deutsch"},
		{"code": "fr", "name": "Français"},
		{"code": "es", "name": "Español"},
		{"code": "it", "name": "Italiano"},
		{"code": "pt", "name": "Português"},
		{"code": "ru", "name": "Русский"},
		{"code": "zh", "name": "中文"},
		{"code": "ja", "name": "日本語"},
		{"code": "ko", "name": "한국어"},
	}
}

// Shutdown cleans up the dictation service
func (d *DictationService) Shutdown() {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Detach every runtime-facing sink before stopping audio. Recognizer and
	// hotkey callbacks may still arrive while AppService drains its goroutines;
	// they must not emit Wails events or write through a TerminalServer that the
	// application is about to stop.
	d.clearRuntimeBindingsLocked()
	if d.app != nil {
		d.app.SetStateChangeCallback(nil)
		d.app.SetErrorCallback(nil)
		d.app.SetVoiceLevelCallback(nil)
		d.app.SetInterimTextCallback(nil)
		d.app.SetKeyboardPopupHandler(nil)
		d.app.Shutdown()
		d.app = nil
	}
	d.initialized = false
}

func (d *DictationService) clearRuntimeBindingsLocked() {
	d.callbacksMu.Lock()
	d.onStateChange = nil
	d.onText = nil
	d.onError = nil
	d.onVoiceLevel = nil
	d.onInterimText = nil
	d.onBufferText = nil
	d.callbacksMu.Unlock()

	d.voiceMu.Lock()
	d.currentVoiceLevel = 0
	d.voiceMu.Unlock()

	d.ptyHandler.mu.Lock()
	d.ptyHandler.termServer = nil
	d.ptyHandler.sessionID = ""
	d.ptyHandler.windowIdx = 0
	d.ptyHandler.mu.Unlock()

	d.setBufferTextChangeCallback(nil)
	d.fieldHandler.mu.Lock()
	d.fieldHandler.onAppendText = nil
	d.fieldHandler.onDeleteChars = nil
	d.fieldHandler.mu.Unlock()
}

func (d *DictationService) setBufferTextChangeCallback(callback func(string)) {
	d.bufferHandler.mu.Lock()
	d.bufferHandler.onTextChange = callback
	d.bufferHandler.mu.Unlock()
}

// SetStateChangeCallback sets the callback for state changes
func (d *DictationService) SetStateChangeCallback(callback func(bool)) {
	d.callbacksMu.Lock()
	defer d.callbacksMu.Unlock()
	d.onStateChange = callback
}

// SetErrorCallback sets the callback for errors
func (d *DictationService) SetErrorCallback(callback func(string, string)) {
	d.callbacksMu.Lock()
	defer d.callbacksMu.Unlock()
	d.onError = callback
}

// SetActiveTmuxSession sets the active session for dictation text output
func (d *DictationService) SetActiveTmuxSession(sessionName string, windowIdx int) {
	d.ptyHandler.SetActiveSession(sessionName, windowIdx)
}

// SetTerminalServer sets the terminal server reference for direct PTY writes
func (d *DictationService) SetTerminalServer(ts *TerminalServer) {
	d.ptyHandler.mu.Lock()
	defer d.ptyHandler.mu.Unlock()
	d.ptyHandler.termServer = ts
}

// GetInputDevices returns the list of available input devices
func (d *DictationService) GetInputDevices() []InputDevice {
	devices := []InputDevice{
		{Name: "", Description: "Default", IsDefault: true},
	}

	// Get PulseAudio devices on Linux
	pulseDevices := dictation.GetPulseAudioInputDevices()
	defaultSource := dictation.GetPulseAudioDefaultSource()

	for _, pd := range pulseDevices {
		devices = append(devices, InputDevice{
			Name:        pd.Name,
			Description: pd.Description,
			IsDefault:   pd.Name == defaultSource,
		})
	}

	return devices
}

// SetInputDevice sets the input device
func (d *DictationService) SetInputDevice(deviceName string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.app == nil {
		return fmt.Errorf("dictation service not initialized")
	}

	d.app.SetSelectedPulseSource(deviceName)

	// Update settings
	settings := d.app.GetSettings()
	settings.PulseAudioSource = deviceName
	return d.app.SaveSettings(settings)
}

// AudioTest performs audio test (record and playback)
func (d *DictationService) AudioTest() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.app == nil {
		return fmt.Errorf("dictation service not initialized")
	}

	return d.app.AudioTest()
}

// SetVoiceLevelCallback sets the callback for voice level updates
func (d *DictationService) SetVoiceLevelCallback(callback func(float64)) {
	d.callbacksMu.Lock()
	defer d.callbacksMu.Unlock()
	d.onVoiceLevel = callback
}

// GetVoiceLevel returns the current voice level (0.0-1.0) for frontend polling
func (d *DictationService) GetVoiceLevel() float64 {
	d.voiceMu.Lock()
	defer d.voiceMu.Unlock()
	return d.currentVoiceLevel
}

// SetInterimTextCallback sets the callback for interim text display (streaming overlay)
func (d *DictationService) SetInterimTextCallback(callback func(string)) {
	d.callbacksMu.Lock()
	defer d.callbacksMu.Unlock()
	d.onInterimText = callback
}

// SetBufferTextCallback sets the callback for buffer text updates
func (d *DictationService) SetBufferTextCallback(callback func(string)) {
	d.callbacksMu.Lock()
	defer d.callbacksMu.Unlock()
	d.onBufferText = callback
}

// applyBufferMode switches the popup handler based on mode and bufferMode setting
func (d *DictationService) applyBufferMode(mode string, bufferMode bool) {
	if d.app == nil {
		return
	}
	fmt.Printf("[Buffer] applyBufferMode mode=%s bufferMode=%v\n", mode, bufferMode)
	if mode == "streaming" && bufferMode {
		fmt.Println("[Buffer] Using BufferTextHandler (popup mode - final only)")
		d.app.SetKeyboardPopupHandler(d.bufferHandler)
		d.app.SetKeyboardPopupDirect(false) // popup mode: only FINAL results go to buffer
	} else {
		fmt.Println("[Buffer] Using PtyTextHandler")
		d.app.SetKeyboardPopupHandler(d.ptyHandler)
		d.app.SetKeyboardPopupDirect(false)
	}
}

// applyFieldMode routes dictation meant for a form field — a task's title,
// say. With the buffer on, the words gather in the buffer first, as they do
// for the terminal: the panel shows them to be corrected, and sending puts
// them into the field. Without it they go into the field as they are heard.
func (d *DictationService) applyFieldMode(mode string, bufferMode bool) {
	if d.app == nil {
		return
	}
	handler := d.fieldTargetHandler(mode, bufferMode)
	fmt.Printf("[Dictation] field target: %T\n", handler)
	d.app.SetKeyboardPopupHandler(handler)
	d.app.SetKeyboardPopupDirect(false)
}

// fieldTargetHandler is the handler a form field's dictation goes through.
func (d *DictationService) fieldTargetHandler(mode string, bufferMode bool) dictation.PopupTextHandler {
	if mode == "streaming" && bufferMode {
		return d.bufferHandler
	}
	return d.fieldHandler
}

// SendBufferText sends the buffer text to the terminal and clears the buffer
func (d *DictationService) SendBufferText() error {
	text := d.bufferHandler.GetText()
	if text == "" {
		return nil
	}

	d.ptyHandler.AppendText(text)
	d.bufferHandler.SetText("")
	return nil
}

// ClearBuffer clears the buffer text
func (d *DictationService) ClearBuffer() {
	d.bufferHandler.SetText("")
}

// GetBufferText returns the current buffer text (for frontend polling)
func (d *DictationService) GetBufferText() string {
	return d.bufferHandler.GetText()
}

// SetBufferText updates the buffer text (from frontend edits)
func (d *DictationService) SetBufferText(text string) {
	d.bufferHandler.mu.Lock()
	d.bufferHandler.text = text
	d.bufferHandler.mu.Unlock()
}

// SetDictationTarget switches the active text handler target
// "terminal" → PtyTextHandler or BufferTextHandler (based on settings)
// "field" → FieldTextHandler (emits events for frontend form fields)
func (d *DictationService) SetDictationTarget(target string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	fmt.Printf("[Dictation] SetDictationTarget: %q (app=%v)\n", target, d.app != nil)
	d.currentTarget = target

	if d.app == nil {
		fmt.Println("[Dictation] SetDictationTarget: app is nil, only setting currentTarget")
		return
	}

	switch target {
	case "field":
		settings := d.app.GetSettings()
		d.applyFieldMode(settings.Mode, settings.BufferMode)
	default:
		fmt.Println("[Dictation] SetDictationTarget: restoring terminal/buffer mode")
		// Restore terminal/buffer mode based on settings
		settings := d.app.GetSettings()
		d.applyBufferMode(settings.Mode, settings.BufferMode)
	}
}

// SetFieldTextCallback sets the callback for field text append events
func (d *DictationService) SetFieldTextCallback(callback func(string)) {
	d.fieldHandler.mu.Lock()
	defer d.fieldHandler.mu.Unlock()
	d.fieldHandler.onAppendText = callback
}

// SetFieldDeleteCallback sets the callback for field text delete events
func (d *DictationService) SetFieldDeleteCallback(callback func(int)) {
	d.fieldHandler.mu.Lock()
	defer d.fieldHandler.mu.Unlock()
	d.fieldHandler.onDeleteChars = callback
}

func (d *DictationService) stateChangeCallback() func(bool) {
	d.callbacksMu.RLock()
	defer d.callbacksMu.RUnlock()
	return d.onStateChange
}

func (d *DictationService) errorCallback() func(string, string) {
	d.callbacksMu.RLock()
	defer d.callbacksMu.RUnlock()
	return d.onError
}

func (d *DictationService) voiceLevelCallback() func(float64) {
	d.callbacksMu.RLock()
	defer d.callbacksMu.RUnlock()
	return d.onVoiceLevel
}

func (d *DictationService) interimTextCallback() func(string) {
	d.callbacksMu.RLock()
	defer d.callbacksMu.RUnlock()
	return d.onInterimText
}

func (d *DictationService) bufferTextCallback() func(string) {
	d.callbacksMu.RLock()
	defer d.callbacksMu.RUnlock()
	return d.onBufferText
}
