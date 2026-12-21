<script lang="ts">
  import { sortByTabOrder } from '../../utils/tabOrder';
  import { firstPerIndex } from '../../utils/firstPerIndex';
  import { keyClaimedByDialog } from '../../utils/dialogKeys';
  import { onMount, onDestroy, createEventDispatcher, tick } from 'svelte';
  import { claimMenu, releaseMenu } from '../../utils/openMenu';
  import AgentIcon from '../common/AgentIcon.svelte';
  import NewTabDialog from '../Dialogs/NewTabDialog.svelte';
  import QuickTerminalDialog from '../Dialogs/QuickTerminalDialog.svelte';
  import TabColorDialog from '../Dialogs/TabColorDialog.svelte';
  import ConfirmDialog from '../Dialogs/ConfirmDialog.svelte';
  import MoveTabDialog from '../Dialogs/MoveTabDialog.svelte';
  import TabViewOrderDialog from '../Dialogs/TabViewOrderDialog.svelte';
  import TabMovePrompts from '../Dialogs/TabMovePrompts.svelte';
  import { isMovableTab, isOnlyTab } from '../../utils/tabMoveRules';
  import { askNewSessionFor, beginTabDrag, endTabDrag, tabMovePrompt } from '../../utils/tabMove';
  import Toast from '../common/Toast.svelte';
  import { sessions, selectedSessionId, selectedWindowIdx, selectWindow, selectedSession, startSession, stopSession, stopTab, startTabCommand, stopTabCommand, restartTab, deleteSession, deleteTab, toggleFavorite, renameTab, reorderTab, loadSessions } from '../../stores/sessions';
  import { duplicateTabs, duplicateTabKey } from '../../stores/duplicateConversations';
  import type { Session } from '../../stores/sessions';
  import { agents, getAgentName } from '../../stores/agents';
  import { get } from 'svelte/store';
  import { t } from '../../i18n';
  import { describeBackendError } from '../../utils/backendError';
  import { matchesShortcut } from '../../stores/shortcuts';
  import { focusTerminal } from '../../utils/focus';
  import { tabStatuses, type TabStatusInfo } from '../../stores/statusLines';
  import { updateBadge, updateTooltip } from '../../utils/updateBadge';
  import StatusIndicator from '../common/StatusIndicator.svelte';
  import * as App from '../../../../wailsjs/go/main/App';
  import { allPalettes, resolveViewBarHidden } from '../../utils/terminalThemes';
  import PalettePicker from '../common/PalettePicker.svelte';
  import { settings, saveSettings } from '../../stores/settings';
  import * as DictationService from '../../../../wailsjs/go/main/DictationService';
  import { dictationTarget, setDictationTarget, dictationPanelForField, INSERT_INTO_FIELD_EVENT } from '../../stores/dictationTarget';
  import { EventsOn, EventsOff } from '../../../../wailsjs/runtime/runtime';
  import type { session } from '../../../../wailsjs/go/models';
  import { afterUnsavedChanges } from '../../stores/unsavedChanges';
  import { autoFocusDialog } from '../../utils/dialogActions';
  import { activeProjectId } from '../../stores/projects';
  import { stoppedTabs, needsQuestion } from '../../utils/startTabs';
  import DialogCloseButton from '../common/DialogCloseButton.svelte';

  interface TabColorTarget {
    Index: number;
    Name: string;
    TextColor?: string;
    BackgroundColor?: string;
  }

  // Dictation state
  export let dictationEnabled = false;
  export let dictationListening = false;
  export let visible = true;
  let voiceLevel = 0;
  let interimText = '';
  let bufferMode = false;
  let streamingMode = false;
  let bufferCloseOnSend = true;
  /**
   * Send the dictated text without pressing Enter.
   *
   * Dictation is not typing: what comes back is often close but not right, and
   * a prompt submitted the moment it is transcribed cannot be corrected. With
   * this on the words land in the agent's composer and Enter stays the user's
   * to press.
   *
   * Stored with the app's settings rather than the dictation service's, because
   * it is the backend's send path that has to know.
   */

  // Read from the store rather than mirrored into a local variable: a copy
  // would be overwritten the moment the store settled, undoing the click.
  $: bufferSendWithoutEnter = $settings?.dictationSendWithoutEnter ?? false;

  /**
   * Throw away whatever is in the dictation buffer, front and back.
   *
   * Both halves matter: clearing only the local copy leaves the backend holding
   * the words, and the next poll would put them straight back.
   */
  async function discardBuffer() {
    bufferText = '';
    lastGoText = '';
    updateEditorDisplay();
    try {
      await DictationService.ClearBuffer();
    } catch (e) {
      console.error('Failed to clear the dictation buffer:', e);
    }
  }

  /**
   * Put the caret back in the terminal after a send, and keep it there.
   *
   * One tick is not enough. The backend announces dictation state over an
   * event, and the handler for it focuses the buffer when listening resumes —
   * so a state message arriving just after the send took the caret straight
   * back, which is why this worked most of the time and not always.
   * Reasserting over the next few frames outlasts that race without guessing
   * a single delay that would be wrong on a slower machine.
   */
  /**
   * Hand the caret back to the terminal.
   *
   * Called after a send and after every way of closing the panel. Sending
   * without Enter leaves the prompt in the agent's composer waiting for exactly
   * that key, and a closed panel leaves the caret nowhere at all, so in both
   * cases the terminal is where the next keystroke should go.
   *
   * One attempt is enough now that the buffer poll no longer selects inside the
   * editor while it is unfocused; the retry loop that used to be here was
   * fighting that, and lost whenever the poll landed after the last try.
   */
  function focusTerminalAfterSend(reason = '') {
    void tick().then(() => {
      // Ask the terminal component rather than reaching for a textarea.
      //
      // querySelector('.xterm-helper-textarea') takes the FIRST match in the
      // document, and the terminal pool keeps every opened tab's instance in
      // the DOM — so it could hand focus to a hidden pane while the visible one
      // stayed dead to the keyboard. The component knows which entry is active
      // and whether it may take focus at all.
      //
      // focusTerminal() from utils/focus is not usable here: it declines while
      // the caret is in a textarea, which after dictation is exactly where it
      // is, and exactly what needs moving.
      window.dispatchEvent(new CustomEvent('terminal:focus'));
      // Whether the focus actually took is the one fact worth having when this
      // is reported again: it separates "nothing tried" from "something took it
      // back", and names the thief. Two frames, because the terminal component
      // defers its own focus by one to let the DOM settle.
      requestAnimationFrame(() => requestAnimationFrame(() => {
        const active = document.activeElement as HTMLElement | null;
        if (active?.classList?.contains('xterm-helper-textarea')) return;
        console.warn('[Dictation] focus did not return to the terminal', {
          reason,
          activeTag: active?.tagName,
          activeClass: active?.className,
          inBuffer: !!active?.closest?.('.dictation-buffer'),
        });
      }));
    });
  }

  /**
   * Close the dictation panel: discard the words and stop listening.
   *
   * The same three steps the close button takes, in one place — Escape and the
   * button must not drift apart, and leaving dictation running behind a closed
   * panel would keep the microphone open with nowhere for the text to go.
   */
  function closeDictationPanel() {
    clearBuffer();
    // This hides the panel by itself, before the backend's state event gets a
    // chance to arrive — and the event is where focus is normally returned. If
    // it is late, or never comes because listening was already off, nothing
    // would hand the caret back. Doing it here too is harmless when the event
    // does arrive: both land on the same terminal.
    dictationListening = false;
    if (dictationIntoField) restoreFieldFocus();
    else focusTerminalAfterSend('close-panel');
    void DictationService.ToggleDictation();
  }

  async function toggleSendWithoutEnter() {
    try {
      await saveSettings({ dictationSendWithoutEnter: !bufferSendWithoutEnter });
    } catch (e) {
      console.error('Failed to save the dictation submit setting:', e);
    }
  }
  let bufferText = '';
  let bufferBusy = false;
  let bufferSyncBusy = false;
  let bufferSyncQueue: Promise<void> = Promise.resolve();
  let bufferEditor: HTMLDivElement;
  let bufferPanel: HTMLDivElement;
  let lastGoText = '';
  let syncTimeout: ReturnType<typeof setTimeout> | null = null;
  let componentMounted = false;

  function onEditorInput() {
    // Read confirmed text (exclude interim span)
    if (!bufferEditor) return;
    const span = bufferEditor.querySelector('.interim-span');
    const savedInterim = span?.textContent || '';
    if (span) span.remove();
    bufferText = bufferEditor.textContent || '';
    // Re-add interim span
    if (savedInterim) appendInterimSpan(savedInterim);
    // Sync back to Go
    if (syncTimeout) clearTimeout(syncTimeout);
    syncTimeout = setTimeout(() => {
      syncTimeout = null;
      const submitted = bufferText;
      // Writes can outlive the debounce that launched them. Serialize them so
      // an older slow bridge call cannot land after a newer one and roll the
      // dictation buffer back to text the user already changed.
      const previous = bufferSyncQueue;
      bufferSyncBusy = true;
      const queued = previous.catch(() => undefined).then(async () => {
        await DictationService.SetBufferText(submitted);
        if (componentMounted) lastGoText = submitted;
      });
      bufferSyncQueue = queued;
      void queued.catch(() => undefined).finally(() => {
        if (bufferSyncQueue === queued) bufferSyncBusy = false;
      });
    }, 100);
  }

  function appendInterimSpan(text: string) {
    if (!bufferEditor) return;
    let span = bufferEditor.querySelector('.interim-span');
    if (text) {
      if (!span) {
        span = document.createElement('span');
        span.className = 'interim-span';
        bufferEditor.appendChild(span);
      }
      span.textContent = text;
    } else if (span) {
      span.remove();
    }
  }

  function updateEditorDisplay() {
    if (!bufferEditor) return;
    bufferEditor.textContent = bufferText;
    appendInterimSpan(interimText);
    // Place cursor at end of confirmed text (before interim span).
    //
    // Only while the editor already holds the caret. Selecting inside a
    // contenteditable element focuses it, and this runs from the 150ms buffer
    // poll: after a send it fired with the caret already handed back to the
    // terminal and pulled it straight back into the panel — so a prompt left in
    // the agent's composer could not be submitted, the Enter went to the buffer
    // instead. Whether it happened at all depended on where the poll landed,
    // which is why it looked intermittent.
    if (document.activeElement !== bufferEditor) return;
    const sel = window.getSelection();
    if (sel && bufferEditor.firstChild?.nodeType === Node.TEXT_NODE) {
      const range = document.createRange();
      range.setStart(bufferEditor.firstChild, bufferEditor.firstChild.textContent?.length || 0);
      range.collapse(true);
      sel.removeAllRanges();
      sel.addRange(range);
    }
  }

  // The same floor the resize handles enforce, so a stored rectangle cannot be
  // restored to a size the user could not have dragged it to.
  const MIN_BUFFER_W = 300;
  const MIN_BUFFER_H = 150;

  // Buffer panel position & size (persists across show/hide while component alive)
  let bufferPanelX: number | null = null;
  let bufferPanelY: number | null = null;
  let bufferPanelW: number | null = null;
  let bufferPanelH: number | null = null;

  // Drag state
  let isDragging = false;
  let geometryInteractionProjectId = '';
  let dragOffsetX = 0;
  let dragOffsetY = 0;

  function onHeaderMousedown(e: MouseEvent) {
    if ((e.target as HTMLElement).closest('.buffer-close')) return;
    isDragging = true;
    geometryInteractionProjectId = $activeProjectId;
    const rect = bufferPanel.getBoundingClientRect();
    dragOffsetX = e.clientX - rect.left;
    dragOffsetY = e.clientY - rect.top;
    if (bufferPanelX === null) {
      bufferPanelX = rect.left;
      bufferPanelY = rect.top;
      bufferPanelW = rect.width;
      bufferPanelH = rect.height;
    }
    document.addEventListener('mousemove', onDragMove);
    document.addEventListener('mouseup', onDragEnd);
    e.preventDefault();
  }

  function onDragMove(e: MouseEvent) {
    if (!isDragging) return;
    bufferPanelX = e.clientX - dragOffsetX;
    bufferPanelY = e.clientY - dragOffsetY;
  }

  function onDragEnd() {
    const projectId = geometryInteractionProjectId;
    geometryInteractionProjectId = '';
    isDragging = false;
    document.removeEventListener('mousemove', onDragMove);
    document.removeEventListener('mouseup', onDragEnd);
    if (projectId === $activeProjectId) rememberBufferGeometry(projectId);
  }

  // Resize state
  let isResizing = false;
  let resizeStartX = 0;
  let resizeStartY = 0;
  let resizeStartW = 0;
  let resizeStartH = 0;
  let resizeStartLeft = 0;
  let resizeStartTop = 0;
  let resizeDir = ''; // e.g. 'n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'

  function onEdgeMousedown(dir: string) {
    return (e: MouseEvent) => {
      isResizing = true;
      geometryInteractionProjectId = $activeProjectId;
      resizeDir = dir;
      const rect = bufferPanel.getBoundingClientRect();
      resizeStartX = e.clientX;
      resizeStartY = e.clientY;
      resizeStartW = rect.width;
      resizeStartH = rect.height;
      resizeStartLeft = rect.left;
      resizeStartTop = rect.top;
      if (bufferPanelX === null) {
        bufferPanelX = rect.left;
        bufferPanelY = rect.top;
      }
      bufferPanelW = rect.width;
      bufferPanelH = rect.height;
      document.addEventListener('mousemove', onResizeMove);
      document.addEventListener('mouseup', onResizeEnd);
      e.preventDefault();
    };
  }

  function onResizeMove(e: MouseEvent) {
    if (!isResizing) return;
    const dx = e.clientX - resizeStartX;
    const dy = e.clientY - resizeStartY;

    if (resizeDir.includes('e')) {
      bufferPanelW = Math.max(MIN_BUFFER_W, resizeStartW + dx);
    }
    if (resizeDir.includes('s')) {
      bufferPanelH = Math.max(MIN_BUFFER_H, resizeStartH + dy);
    }
    if (resizeDir.includes('w')) {
      const newW = Math.max(MIN_BUFFER_W, resizeStartW - dx);
      bufferPanelX = resizeStartLeft + (resizeStartW - newW);
      bufferPanelW = newW;
    }
    if (resizeDir.includes('n')) {
      const newH = Math.max(MIN_BUFFER_H, resizeStartH - dy);
      bufferPanelY = resizeStartTop + (resizeStartH - newH);
      bufferPanelH = newH;
    }
  }

  function onResizeEnd() {
    const projectId = geometryInteractionProjectId;
    geometryInteractionProjectId = '';
    isResizing = false;
    resizeDir = '';
    document.removeEventListener('mousemove', onResizeMove);
    document.removeEventListener('mouseup', onResizeEnd);
    if (projectId === $activeProjectId) rememberBufferGeometry(projectId);
  }

  /**
   * Keeping the buffer window where it was put.
   *
   * Stored as pixels rather than as a fraction of the window: it is a panel
   * the user drags to a spot that suits them — beside the terminal, out of the
   * way of something — and a proportion of a different-sized screen is not
   * that spot. The cost of pixels is a saved position that no longer fits,
   * which is corrected when it is applied rather than when it is stored.
   */

  /** Bring a remembered rectangle back inside the window it is opening in.
   *
   *  The screen it was saved on may be gone: a laptop undocked from a second
   *  monitor, a window that was full-screen and now is not. Without this the
   *  panel opens off-screen, and since it is dragged by its own header there
   *  is no way to bring it back. */
  function fitToViewport(rect: { x: number; y: number; w: number; h: number }) {
    const maxW = Math.max(MIN_BUFFER_W, window.innerWidth - 16);
    const maxH = Math.max(MIN_BUFFER_H, window.innerHeight - 16);
    const w = Math.min(Math.max(rect.w, MIN_BUFFER_W), maxW);
    const h = Math.min(Math.max(rect.h, MIN_BUFFER_H), maxH);
    return {
      w,
      h,
      // Clamped so at least the header stays reachable; a panel pushed fully
      // past the edge cannot be dragged back.
      x: Math.min(Math.max(rect.x, 0), Math.max(0, window.innerWidth - w)),
      y: Math.min(Math.max(rect.y, 0), Math.max(0, window.innerHeight - h)),
    };
  }

  function applyStoredBufferGeometry() {
    const stored = $settings?.dictationBuffer;
    if (!stored || !stored.w || !stored.h) {
      // No saved rectangle in the replacement project means the component's
      // CSS default, not the previous project's coordinates.
      bufferPanelX = null;
      bufferPanelY = null;
      bufferPanelW = null;
      bufferPanelH = null;
      return;
    }
    const fitted = fitToViewport({ x: stored.x, y: stored.y, w: stored.w, h: stored.h });
    bufferPanelX = fitted.x;
    bufferPanelY = fitted.y;
    bufferPanelW = fitted.w;
    bufferPanelH = fitted.h;
  }

  // TabBar stays mounted across project changes. Track both identity and the
  // stored rectangle so the defaults published during invalidation and the
  // authoritative settings loaded afterwards are each applied in order.
  let restoredBufferGeometryKey = '';
  $: {
    const geometryKey = `${$activeProjectId}:${JSON.stringify($settings.dictationBuffer ?? null)}`;
    if (!isDragging && !isResizing && geometryKey !== restoredBufferGeometryKey) {
      restoredBufferGeometryKey = geometryKey;
      applyStoredBufferGeometry();
    }
  }

  /**
   * Pull the panel back inside a window that has shrunk.
   *
   * Not saved: a temporarily small window should not overwrite the size the
   * user chose in a large one, or maximising again would leave the panel at
   * whatever fitted while it was small.
   */
  function keepBufferOnScreen() {
    if (bufferPanelX === null || bufferPanelY === null) return;
    if (!bufferPanelW || !bufferPanelH) return;
    const fitted = fitToViewport({
      x: bufferPanelX, y: bufferPanelY, w: bufferPanelW, h: bufferPanelH,
    });
    bufferPanelX = fitted.x;
    bufferPanelY = fitted.y;
    bufferPanelW = fitted.w;
    bufferPanelH = fitted.h;
  }

  /** Saved after a drag or resize ends, not during: a save per mousemove would
   *  write the settings file dozens of times a second. */
  function rememberBufferGeometry(projectId = $activeProjectId) {
    if (bufferPanelX === null || bufferPanelY === null) return;
    if (!bufferPanelW || !bufferPanelH) return;
    saveSettings({
      dictationBuffer: {
        x: Math.round(bufferPanelX),
        y: Math.round(bufferPanelY),
        w: Math.round(bufferPanelW),
        h: Math.round(bufferPanelH),
      },
    }, projectId);
  }

  $: bufferPanelStyle = bufferPanelX !== null
    ? `left: ${bufferPanelX}px; top: ${bufferPanelY}px; transform: none;` +
      (bufferPanelW ? ` width: ${bufferPanelW}px;` : '') +
      (bufferPanelH ? ` height: ${bufferPanelH}px;` : '')
    : '';

  const dispatch = createEventDispatcher();

  let windows: session.WindowInfo[] = [];

  // The tab being moved, while the move is in flight.
  //
  // Declared beside `windows` because both the drop handler and the poll read
  // it, and the poll comes first in the file: a `let` used before its
  // declaration is a runtime error, not a hoisted undefined.
  //
  // The reorder is applied to `windows` at once and confirmed by the reload
  // afterwards; this marks the gap between the two, during which the poll
  // must not sort by the order the store still holds.
  let movingTabWindowIdx: number | null = null;
  let lastSessionId: string | null = null;
  let lastProjectId = '';
  let pollTimeout: ReturnType<typeof setTimeout> | null = null;
  let windowsLoadGeneration = 0;
  let showNewTabDialog = false;
  let newTabSessionId = '';
  let showQuickTerminalDialog = false;
  let quickTerminalSessionId = '';
  let showDeleteConfirm = false;
  let deleteSessionTarget: { projectId: string; sessionId: string; name: string } | null = null;
  let showDeleteTabConfirm = false;
  let deleteTabTarget: { projectId: string; sessionId: string; windowIdx: number } | null = null;
  let showRunCommandEditor = false;
  let runCommandValue = '';
  let runCommandTarget: { projectId: string; sessionId: string; windowIdx: number; generation: number } | null = null;
  let runCommandGeneration = 0;
  let showExtraArgsEditor = false;
  let showTabColorDialog = false;
  let tabColorTarget: TabColorTarget | null = null;
  let tabColorSessionId = '';
  let extraArgsValue = '';
  let extraArgsTarget: { projectId: string; sessionId: string; windowIdx: number; generation: number } | null = null;
  let extraArgsGeneration = 0;
  let showErrorToast = false;
  let errorMessage = '';
  let errorToastRevision = 0;
  // The tab being sent to another session from its menu.
  let showMoveTabDialog = false;
  let moveTabTarget = { sessionId: '', windowIdx: 0, name: '', onlyTab: false };

  function handleCommandNewTab() {
    const session = get(selectedSession);
    if (!visible || session?.status !== 'running') return;
    newTabSessionId = session.id;
    showNewTabDialog = true;
  }

  // The dialogs this component owns, by state rather than by rendered DOM.
  function tabBarDialogOpen(): boolean {
    return showNewTabDialog || showQuickTerminalDialog || showDeleteConfirm ||
      showDeleteTabConfirm || showStopRunnerConfirm || showRunCommandEditor || showExtraArgsEditor ||
      showTabColorDialog || showMoveTabDialog ||
      get(tabMovePrompt) !== null;
  }

  // Restore terminal focus when TabBar-local dialogs close
  let prevTabBarDialogOpen = false;
  $: {
    const open = showNewTabDialog || showQuickTerminalDialog || showDeleteConfirm || showDeleteTabConfirm || showStopRunnerConfirm || showRunCommandEditor || showExtraArgsEditor || showTabColorDialog || showMoveTabDialog || $tabMovePrompt !== null;
    if (prevTabBarDialogOpen && !open) {
      focusTerminal();
    }
    prevTabBarDialogOpen = open;
  }

  // Dictation event listeners
  let dictationCleanup: (() => void) | null = null;

  /** Whether the focus is in a note with several pages and the key is one of
   *  its page keys — the note steps its pages then, not the tabs. */
  function notePagesTakeKey(e: KeyboardEvent): boolean {
    const note = e.target instanceof Element ? e.target.closest('[data-note-pages]') : null;
    if (!note || Number(note.getAttribute('data-note-pages')) < 2) return false;
    return matchesShortcut(e, 'notes.nextPage') || matchesShortcut(e, 'notes.prevPage');
  }

  // Ctrl+PageUp/PageDown to switch window tabs, Ctrl+T to open one
  function handleWindowTabKeydown(e: KeyboardEvent) {
    if (!visible) return;
    // Matched against the configured bindings rather than hard-coded keys, so
    // rebinding tab navigation in settings reaches this too.
    if (matchesShortcut(e, 'tab.newTerminal')) {
      // Not only the rendered overlay: `show` is set here but the element it
      // creates does not exist until Svelte's next tick, so a key held long
      // enough to auto-repeat gets past a DOM-only check and opens the dialog
      // twice — two terminals from one press.
      if (tabBarDialogOpen() || document.querySelector('.dialog-overlay') || keyClaimedByDialog()) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.repeat) return;
      const session = get(selectedSession);
      if (session?.status !== 'running') return;
      quickTerminalSessionId = session.id;
      showQuickTerminalDialog = true;
      return;
    }
    if (matchesShortcut(e, 'tab.new')) {
      if (tabBarDialogOpen() || document.querySelector('.dialog-overlay') || keyClaimedByDialog()) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.repeat) return;
      // Through the same guard the palette's action uses: a tab can only be
      // opened on a session that is running.
      handleCommandNewTab();
      return;
    }
    const wantsNext = matchesShortcut(e, 'tab.next');
    const wantsPrev = matchesShortcut(e, 'tab.prev');
    if (!wantsNext && !wantsPrev) return;
    // In a note of several pages the same keys step its pages (they share
    // them by design, see sharesKeysWith); this handler runs first, in the
    // capture phase, so it has to step aside.
    if (notePagesTakeKey(e)) return;
    if (windows.length <= 1) return;
    if (document.querySelector('.dialog-overlay') || keyClaimedByDialog()) return;

    e.preventDefault();
    e.stopPropagation();

    const currentIdx = windows.findIndex(w => w.Index === $selectedWindowIdx);
    if (currentIdx === -1) return;

    let newIdx: number;
    if (wantsNext) {
      newIdx = (currentIdx + 1) % windows.length;
    } else {
      newIdx = (currentIdx - 1 + windows.length) % windows.length;
    }
    // Same path as a click, so the keyboard and the mouse agree on what a tab
    // switch does — including leaving the diff to the incoming tab's memory.
    handleTabClick(windows[newIdx].Index);
  }

  onMount(async () => {
    componentMounted = true;
    window.addEventListener('keydown', handleWindowTabKeydown, true);
    window.addEventListener('click', handleTabContextWindowClick);
    window.addEventListener('command:new-tab', handleCommandNewTab);
    // The window can shrink under a panel that was placed in a larger one —
    // the app resized, a monitor unplugged — and the panel is dragged by its
    // own header, so once it is off-screen there is no way to fetch it back.
    window.addEventListener('resize', keepBufferOnScreen);

    // Get initial dictation state
    try {
      const settings = await DictationService.GetDictationSettings();
      dictationEnabled = settings.enabled;
      bufferMode = settings.bufferMode && settings.mode === 'streaming';
      streamingMode = settings.mode === 'streaming';
      bufferCloseOnSend = settings.bufferCloseOnSend !== false;
    } catch (e) {
      console.error('[Dictation] Failed to get settings:', e);
    }
    // GetDictationSettings crosses the bridge. If the component was destroyed
    // while it awaited, registering the event listeners below would happen
    // after onDestroy had already run and they would leak permanently.
    if (!componentMounted) return;

    // Declared before subscribing: a runtime may deliver the current state
    // synchronously from EventsOn, and that callback starts these pollers.
    let voiceLevelPollId: ReturnType<typeof setInterval> | null = null;
    let voiceLevelRequestPending = false;
    let bufferTextPollId: ReturnType<typeof setInterval> | null = null;
    let bufferTextRequestPending = false;

    // Listen for dictation state changes (App.svelte uses 'dictation:state')
    const unsubState = EventsOn('dictation:state', (listening: boolean) => {
      console.log('[Buffer] State change - listening:', listening, 'bufferMode:', bufferMode);
      dictationListening = listening;
      if (listening) {
        startVoiceLevelPoll();
        dictationIntoField = !notesFieldCleanup && get(dictationTarget) === 'field';
        if (dictationIntoField && !bufferMode) {
          // A dialog's field owns this dictation: the caret stays in it.
        } else if (notesFieldCleanup) {
          // Notes field dictation active - focus notes textarea
          tick().then(() => {
            const notesTextarea = document.querySelector('.notes-textarea') as HTMLTextAreaElement;
            notesTextarea?.focus();
          });
        } else if (bufferMode) {
          if (dictationIntoField) fieldBeforeBuffer = document.activeElement as HTMLElement | null;
          console.log('[Buffer] Starting buffer text poll');
          startBufferTextPoll();
          tick().then(() => bufferEditor?.focus());
        } else if (streamingMode) {
          // Live preview mode: return focus to terminal. Same reason as
          // focusTerminalAfterSend for going through the component: the pool
          // keeps hidden panes in the DOM, and the first textarea in document
          // order need not belong to the visible one.
          focusTerminalAfterSend('live-preview-started');
        }
      } else {
        stopVoiceLevelPoll();
        stopBufferTextPoll();
        cleanupNotesField();
        // Dictation stopped with words still in the buffer.
        //
        // The buffer lives in the backend and outlived the session that filled
        // it: stopping only stopped the polling, so the next time dictation was
        // switched on, a sentence spoken and abandoned an hour earlier
        // reappeared and was ready to send. Text that was never sent was never
        // meant to be kept — the close button already discarded it, and
        // stopping any other way should too.
        void discardBuffer();
        // The panel is going away; the caret has to land somewhere.
        //
        // Every way of closing arrives here — the hotkey pressed a second time,
        // Escape, the close button — and none of them returned focus, so the
        // terminal stayed dead to the keyboard until it was clicked. Sending
        // has its own call for this, which is why closing without sending was
        // the case that kept failing.
        if (dictationIntoField) restoreFieldFocus();
        else if (bufferMode) focusTerminalAfterSend('dictation-stopped');
        dictationIntoField = false;
      }
    });

    // Poll voice level via bound method (Wails events unreliable at high frequency)
    function startVoiceLevelPoll() {
      if (voiceLevelPollId) return;
      voiceLevelPollId = setInterval(async () => {
        if (!dictationListening) return;
        try {
          if (voiceLevelRequestPending) return;
          voiceLevelRequestPending = true;
          const level = await DictationService.GetVoiceLevel();
          if (componentMounted && dictationListening) voiceLevel = level;
        } catch (_) {}
        finally { voiceLevelRequestPending = false; }
      }, 80);
    }
    function stopVoiceLevelPoll() {
      if (voiceLevelPollId) {
        clearInterval(voiceLevelPollId);
        voiceLevelPollId = null;
      }
      voiceLevel = 0;
    }

    // Poll buffer text via bound method
    function startBufferTextPoll() {
      if (bufferTextPollId) return;
      bufferTextPollId = setInterval(async () => {
        if (!dictationListening || !bufferMode || bufferTextRequestPending || bufferSyncBusy || bufferBusy) return;
        bufferTextRequestPending = true;
        try {
          const text = await DictationService.GetBufferText();
          if (componentMounted && dictationListening && !bufferSyncBusy && !bufferBusy && text !== lastGoText) {
            lastGoText = text;
            bufferText = text;
            updateEditorDisplay();
          }
        } catch (_) {}
        finally { bufferTextRequestPending = false; }
      }, 150);
    }
    function stopBufferTextPoll() {
      if (bufferTextPollId) {
        clearInterval(bufferTextPollId);
        bufferTextPollId = null;
      }
    }

    // Listen for dictation enabled changes from settings dialog
    const unsubEnabled = EventsOn('dictation:enabledChange', (enabled: boolean) => {
      dictationEnabled = enabled;
    });

    // Listen for interim text from streaming recognizer
    const unsubInterim = EventsOn('dictation:interimText', (text: string) => {
      interimText = text || '';
      if (streamingMode && dictationListening && !fieldWithoutPanel) {
        appendInterimSpan(interimText);
      }
    });

    // Listen for settings changes (buffer mode toggle)
    const unsubSettings = EventsOn('dictation:settingsChanged', async () => {
      try {
        const settings = await DictationService.GetDictationSettings();
        bufferMode = settings.bufferMode && settings.mode === 'streaming';
        streamingMode = settings.mode === 'streaming';
        bufferCloseOnSend = settings.bufferCloseOnSend !== false;
      } catch (_) {}
    });

    // Window-level Ctrl+S / Ctrl+Enter handler as fallback for contenteditable issues in WebKit
    function windowKeydownHandler(e: KeyboardEvent) {
      if (!bufferMode || !dictationListening) return;
      const bufferVisible = document.querySelector('.dictation-buffer');
      if (!bufferVisible) return;
      // Ctrl+S always works reliably in WebKit
      if ((e.key === 's' || e.key === 'S') && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        e.stopPropagation();
        sendBuffer();
        return;
      }
      // Ctrl+Enter as fallback
      if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
        e.preventDefault();
        e.stopPropagation();
        sendBuffer();
      }
    }
    window.addEventListener('keydown', windowKeydownHandler, true); // capture phase

    dictationCleanup = () => {
      unsubState();
      stopVoiceLevelPoll();
      stopBufferTextPoll();
      unsubEnabled();
      unsubInterim();
      unsubSettings();
      window.removeEventListener('keydown', windowKeydownHandler, true);
    };
  });

  onDestroy(() => {
    componentMounted = false;
    window.removeEventListener('keydown', handleWindowTabKeydown, true);
    window.removeEventListener('click', handleTabContextWindowClick);
    window.removeEventListener('command:new-tab', handleCommandNewTab);
    window.removeEventListener('resize', keepBufferOnScreen);
    stopPolling();
    if (syncTimeout) {
      clearTimeout(syncTimeout);
      syncTimeout = null;
    }
    // A component teardown can happen mid-drag/resize, before mouseup. Remove
    // the document listeners explicitly so they do not retain this TabBar.
    document.removeEventListener('mousemove', onDragMove);
    document.removeEventListener('mouseup', onDragEnd);
    document.removeEventListener('mousemove', onResizeMove);
    document.removeEventListener('mouseup', onResizeEnd);
    if (dictationCleanup) {
      dictationCleanup();
    }
  });

  // Notes field dictation routing
  let notesFieldCleanup: (() => void) | null = null;
  /**
   * The dictation running is a dialog field's — a task's title, say — and not
   * the terminal's. Its words go into that field, so the panel here would only
   * cover the dialog, take its caret and empty itself as each sentence left.
   */
  let dictationIntoField = false;
  /**
   * With the buffer on, a field's dictation does use the panel: the words
   * gather there to be corrected, and Send puts them into the field. Without
   * it they go straight into the field and the panel stays shut.
   */
  $: panelForField = dictationIntoField && bufferMode;
  $: fieldWithoutPanel = dictationIntoField && !bufferMode;
  $: dictationPanelForField.set(dictationListening && panelForField);
  /** The field the panel took the caret from, to give it back. */
  let fieldBeforeBuffer: HTMLElement | null = null;

  function restoreFieldFocus() {
    const field = fieldBeforeBuffer;
    fieldBeforeBuffer = null;
    void tick().then(() => { if (field?.isConnected) field.focus(); });
  }

  function setupNotesFieldListeners() {
    const unsubText = EventsOn('dictation:fieldText', (text: string) => {
      const el = document.querySelector('.notes-textarea') as HTMLTextAreaElement;
      if (el) {
        const start = el.selectionStart ?? el.value.length;
        const end = el.selectionEnd ?? el.value.length;
        el.value = el.value.substring(0, start) + text + el.value.substring(end);
        el.selectionStart = el.selectionEnd = start + text.length;
        el.dispatchEvent(new Event('input', { bubbles: true }));
      }
    });
    const unsubDelete = EventsOn('dictation:fieldDelete', (count: number) => {
      const el = document.querySelector('.notes-textarea') as HTMLTextAreaElement;
      if (el && count > 0) {
        const start = el.selectionStart ?? el.value.length;
        const deleteFrom = Math.max(0, start - count);
        el.value = el.value.substring(0, deleteFrom) + el.value.substring(start);
        el.selectionStart = el.selectionEnd = deleteFrom;
        el.dispatchEvent(new Event('input', { bubbles: true }));
      }
    });
    notesFieldCleanup = () => {
      unsubText();
      unsubDelete();
    };
  }

  function cleanupNotesField() {
    if (notesFieldCleanup) {
      notesFieldCleanup();
      notesFieldCleanup = null;
      setDictationTarget('terminal').catch(() => {});
    }
  }

  async function toggleDictation() {
    if (!dictationEnabled) return;
    try {
      // If starting dictation while notes view is active, target the notes field
      if (!dictationListening && activeView === 'notes') {
        await setDictationTarget('field');
        setupNotesFieldListeners();
      }
      await DictationService.ToggleDictation();
    } catch (e) {
      cleanupNotesField();
      console.error('[Dictation] Toggle failed:', e);
      errorMessage = `Dictation error: ${e}`;
      errorToastRevision++;
      showErrorToast = true;
    }
  }

  async function sendBuffer() {
    if (!bufferText.trim() || bufferBusy) return;
    const submitted = bufferText;
    const sid = get(selectedSessionId);
    const widx = get(selectedWindowIdx);
    const projectId = get(activeProjectId);
    // Captured now: a field's buffer goes to that field, whatever happens to
    // the dictation while the send is under way.
    const intoField = dictationIntoField;
    if (!sid && !intoField) return;
    bufferBusy = true;
    try {
      // A debounced/in-flight editor sync must finish before ClearBuffer, or it
      // can land afterwards and resurrect the prompt that was just sent.
      if (syncTimeout) {
        clearTimeout(syncTimeout);
        syncTimeout = null;
      }
      await bufferSyncQueue.catch(() => undefined);
      // Use App.SendPrompt which mirrors the TUI approach:
      // 1. tmux send-keys -l (literal text)
      // 2. 50ms delay
      // 3. tmux send-keys Enter (separate key event)
      // Direct PTY write of text+\r doesn't trigger readline submit.
      // Name and snapshot the tab as well as the text before the await. A tab
      // switch while SendPromptToWindow is running must not redirect this send,
      // and a second click/key path must not submit the same prompt twice.
      if (intoField) {
        // Dictated for a dialog's field: the text goes there, at its caret,
        // and not to the terminal.
        window.dispatchEvent(new CustomEvent(INSERT_INTO_FIELD_EVENT, { detail: submitted }));
      } else {
        if (!sid) return;
        await App.SendPromptToWindow(sid, widx, submitted, projectId);
      }
      if (projectId !== get(activeProjectId)) return;
      // From here the prompt is committed. Clear the visible copy before the
      // second bridge call: if backend cleanup fails, leaving the text in the
      // sendable editor invites an accidental duplicate submission.
      bufferText = '';
      lastGoText = '';
      if (bufferEditor) bufferEditor.textContent = '';
      try {
        await DictationService.ClearBuffer();
      } catch (clearError) {
        // SetBufferText reaches the same storage through a simpler operation
        // and is a useful fallback. If both fail, suppress the old backend text
        // from the poll and surface the recovery problem, but never offer the
        // already-sent prompt as though it were unsent.
        lastGoText = submitted;
        try {
          await DictationService.SetBufferText('');
          lastGoText = '';
        } catch {
          errorMessage = `Dictation buffer cleanup failed: ${clearError}`;
          errorToastRevision++;
          showErrorToast = true;
        }
      }
      // Close buffer window and stop dictation if configured
      if (bufferCloseOnSend) {
        dictationListening = false;
        await DictationService.ToggleDictation();
      }
      // Focus goes back to the terminal either way.
      //
      // It used to happen only when the panel closed, so with the panel kept
      // open the caret stayed in it — and sending without Enter leaves a
      // prompt in the agent's composer waiting for exactly that key, which
      // then went to the dictation buffer instead.
      if (intoField) restoreFieldFocus();
      else focusTerminalAfterSend('send');
    } catch (e) {
      console.error('[Dictation] Send buffer failed:', e);
    } finally {
      bufferBusy = false;
    }
  }

  async function clearBuffer() {
    if (bufferBusy) return;
    bufferBusy = true;
    try {
      if (syncTimeout) {
        clearTimeout(syncTimeout);
        syncTimeout = null;
      }
      await bufferSyncQueue.catch(() => undefined);
      await DictationService.ClearBuffer();
      bufferText = '';
      lastGoText = '';
      if (bufferEditor) bufferEditor.textContent = '';
    } catch (e) {
      console.error('[Dictation] Clear buffer failed:', e);
    } finally {
      bufferBusy = false;
    }
  }

  // Track if Ctrl is held (WebKit contenteditable may not always report ctrlKey on Enter)
  let ctrlHeld = false;

  function handleBufferKeydown(e: KeyboardEvent) {
    if (e.key === 'Control') {
      ctrlHeld = true;
    }
    // Ctrl+S to send
    if ((e.key === 's' || e.key === 'S') && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      e.stopPropagation();
      sendBuffer();
      return;
    }
    // Ctrl+Enter to send
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey || ctrlHeld)) {
      e.preventDefault();
      e.stopPropagation();
      sendBuffer();
      return;
    }
    if (e.key === 'Escape') {
      // Closes the window, rather than only emptying it. Escape used to
      // clear the text and leave the panel sitting there, which meant
      // reaching for the mouse to finish dismissing a thought one had
      // decided against. Emptying it is what the bin button is for.
      e.preventDefault();
      e.stopPropagation();
      closeDictationPanel();
    }
  }

  function handleBufferKeyup(e: KeyboardEvent) {
    if (e.key === 'Control') {
      ctrlHeld = false;
    }
  }

  // WebKit contenteditable: Ctrl+Enter may arrive as beforeinput "insertParagraph"
  // instead of a proper keydown with ctrlKey. Catch it here.
  function handleBeforeInput(e: InputEvent) {
    if (e.inputType === 'insertParagraph' && ctrlHeld) {
      e.preventDefault();
      sendBuffer();
    }
  }

  // Load windows when session changes or status changes
  async function loadWindowsForSession(
    sessionId: string | null,
    _status?: string,
    panelVisible = true,
    projectId = get(activeProjectId),
  ) {
    const generation = ++windowsLoadGeneration;
    if (projectId !== get(activeProjectId)) return;
    const projectChanged = !!lastProjectId && lastProjectId !== projectId;
    if (projectChanged) {
      // Do not leave A's tab names visible during B's initial 300 ms tmux
      // settle delay when both projects reuse the same session id.
      windows = [];
      if (pollTimeout) {
        clearTimeout(pollTimeout);
        pollTimeout = null;
      }
    }
    if (!panelVisible) {
      stopPolling();
      return;
    }
    if (!sessionId) {
      windows = [];
      stopPolling();
      return;
    }

    // Check if session is running
    const sess = get(sessions).find(s => s.id === sessionId);
    if (!sess) {
      windows = [];
      stopPolling();
      return;
    }

    // If session is not running, show stored followedWindows as tabs
    if (sess.status !== 'running') {
      stopPolling();
      // Always show main tab (index 0) plus any followedWindows
      const mainTab = {
        Index: 0,
        Name: sess.name,
        Agent: sess.agent,
        Dead: false,
        ExitStatus: -1,
        Active: true,
        Followed: false,
        TextColor: sess.tabTextColor || '',
        BackgroundColor: sess.tabBackgroundColor || ''
      };

      if (sess.followedWindows && sess.followedWindows.length > 0) {
        // Convert followedWindows to window format for display
        const followedTabs = firstPerIndex(sess.followedWindows, (fw: any) => fw.index, 0).map((fw: any) => ({
          Index: fw.index,
          Name: fw.name || `Tab ${fw.index}`,
          Agent: fw.agent || sess.agent,
          Dead: false,
          // Nothing has been asked of tmux yet, so the status is unknown
          // rather than zero, which would read as "exited cleanly".
          ExitStatus: -1,
          Active: false,
          Followed: true,
          TextColor: fw.text_color || '',
          BackgroundColor: fw.background_color || ''
        }));
        windows = sortByTabOrder([mainTab, ...followedTabs], sess.tabOrder, (w: any) => w.Index);
      } else {
        windows = [mainTab];
      }
      lastProjectId = projectId;
      lastSessionId = sessionId;
      return;
    }

    // Small delay when session just became running to let tmux windows initialize
    const wasRunningBefore = lastProjectId === projectId && lastSessionId === sessionId && windows.length > 0;
    if (!wasRunningBefore) {
      await new Promise(r => setTimeout(r, 300));
      if (generation !== windowsLoadGeneration || projectId !== get(activeProjectId) || sessionId !== get(selectedSessionId)) return;
    }

    try {
      const list = await App.GetWindowList(sessionId);
      if (generation !== windowsLoadGeneration || projectId !== get(activeProjectId) || sessionId !== get(selectedSessionId)) return;
      // Not while a reorder is in flight.
      //
      // The order here comes from the session store, which still holds the
      // one from before the drop until the reload lands. Sorting by it would
      // put the tab back where it was, in front of the user, and then move it
      // again a moment later.
      if (movingTabWindowIdx !== null) return;
      windows = sortByTabOrder(list || [], sess.tabOrder, (w: any) => w.Index);

      // Start polling if not already
      if (!pollTimeout) {
        startPolling();
      }
    } catch (e) {
      if (generation !== windowsLoadGeneration || projectId !== get(activeProjectId) || sessionId !== get(selectedSessionId)) return;
      console.error('Failed to load windows:', e);
      windows = [];
    }

    lastProjectId = projectId;
    lastSessionId = sessionId;
  }

  function startPolling() {
    if (pollTimeout || !visible) return;
    pollTimeout = setTimeout(async () => {
      pollTimeout = null;
      const sessionId = get(selectedSessionId);
      if (sessionId && visible) {
        await loadWindowsForSession(sessionId, undefined, visible, get(activeProjectId));
      }
      if (get(selectedSessionId) && visible) startPolling();
    }, 5000); // 5 seconds to reduce CPU usage
  }

  function stopPolling() {
    windowsLoadGeneration++;
    if (pollTimeout) {
      clearTimeout(pollTimeout);
      pollTimeout = null;
    }
  }

  // React to session changes AND status changes
  $: currentSessionStatus = $sessions.find(s => s.id === $selectedSessionId)?.status;
  $: loadWindowsForSession($selectedSessionId, currentSessionStatus, visible, $activeProjectId);

  // Per-tab activity (busy/waiting/idle) for the current session, so each tab
  // header shows its own status dot — you can see at a glance WHICH tab is
  // waiting/working without opening it. Keyed by window index.
  $: tabActivityByIdx = (() => {
    const map: Record<number, 'idle' | 'busy' | 'waiting'> = {};
    const list = $selectedSessionId ? $tabStatuses[$selectedSessionId] : undefined;
    if (list) {
      for (const ts of list) map[ts.windowIdx] = ts.activity;
    }
    return map;
  })();

  // Per-tab runner state, keyed by window index. Only a tab with a command
  // of its own appears here, which is what keeps the start/stop control off
  // every other tab.
  $: tabRunByIdx = (() => {
    const map: Record<number, { command: string; state: 'running' | 'stopped' | 'failed' }> = {};
    const list = $selectedSessionId ? $tabStatuses[$selectedSessionId] : undefined;
    if (list) {
      for (const ts of list) {
        if (ts.runCommand && ts.runState) {
          map[ts.windowIdx] = { command: ts.runCommand, state: ts.runState };
        }
      }
    }
    return map;
  })();

  // Which runner is mid-start or mid-stop, so the control shows it is
  // working and a second click cannot stack two operations.
  let runnerBusyIdx: number | null = null;
  let showStopRunnerConfirm = false;
  let stopRunnerTarget: { projectId: string; sessionId: string; windowIdx: number; command: string } | null = null;

  /** ▶ starts; ■ asks first, since stopping a server loses what it held. */
  async function toggleRunner(windowIdx: number) {
    if (runnerBusyIdx !== null) return;
    const runner = tabRunByIdx[windowIdx];
    const sessionId = $selectedSessionId;
    if (!runner || !sessionId) return;

    if (runner.state === 'running') {
      stopRunnerTarget = {
        projectId: get(activeProjectId), sessionId, windowIdx, command: runner.command,
      };
      showStopRunnerConfirm = true;
      return;
    }
    await runRunnerOperation(sessionId, windowIdx, () => startTabCommand(sessionId, windowIdx));
  }

  function confirmStopRunner() {
    const target = stopRunnerTarget;
    stopRunnerTarget = null;
    if (!target) return;
    // The same identity re-check the tab deletion does: a confirmation can
    // outlive the project or session it was asked about.
    if ($selectedSessionId !== target.sessionId || get(activeProjectId) !== target.projectId) return;
    void runRunnerOperation(target.sessionId, target.windowIdx,
      () => stopTabCommand(target.sessionId, target.windowIdx));
    focusTerminal();
  }

  function cancelStopRunner() {
    stopRunnerTarget = null;
    focusTerminal();
  }

  async function runRunnerOperation(sessionId: string, windowIdx: number, operation: () => Promise<void>) {
    runnerBusyIdx = windowIdx;
    try {
      await operation();
    } catch (e) {
      errorMessage = String(e);
      errorToastRevision++;
      showErrorToast = true;
    } finally {
      if (runnerBusyIdx === windowIdx) runnerBusyIdx = null;
    }
  }

  // Per-tab agent update notice, keyed by window index, for the small arrow
  // after the tab's name (the session list shows the same).
  $: tabUpdateByIdx = (() => {
    const map: Record<number, TabStatusInfo> = {};
    const list = $selectedSessionId ? $tabStatuses[$selectedSessionId] : undefined;
    if (list) {
      for (const ts of list) if (ts.update) map[ts.windowIdx] = ts;
    }
    return map;
  })();

  // Update active tmux session for dictation text output
  $: if ($selectedSessionId && dictationEnabled) {
    DictationService.SetActiveTmuxSession($selectedSessionId, $selectedWindowIdx ?? 0);
  }

  // Tab rename state
  let renamingTabIndex: number | null = null;
  let renameTarget: { projectId: string; sessionId: string; windowIdx: number; generation: number } | null = null;
  let renameGeneration = 0;
  let tabRenameValue = '';
  let tabRenameInput: HTMLInputElement;

  // Tab context menu state
  let showTabContextMenu = false;
  let tabContextMenuX = 0;
  let tabContextMenuY = 0;
  let tabContextMenuIndex: number | null = null;
  let tabContextMenuName = '';

  // Moving to ANOTHER tab leaves the diff alone: each tab remembers whether it
  // was left on it (MainPanel's tabDiffMemory), so the incoming tab decides.
  // Closing it here unconditionally was worse than redundant — selectWindow
  // updates the store first, so the reactive block has already restored the
  // incoming tab's state, and the close then wiped THAT tab's memory instead of
  // the one being left.
  //
  // Clicking the tab you are already on is the exception, and the only way back
  // from the diff by mouse. The store does not change, so nothing reacts and
  // the click did nothing at all — the tab looked unclickable while the diff
  // was open. Here the click can only mean "show me this tab".
  function handleTabClick(index: number) {
    // Clicking the tab you are already on means "show me this tab" — and what
    // that means is the terminal. Whichever view is over it (the diff, notes,
    // the file browser, tasks) is what the click is asking to get out of; there
    // is nothing else it could mean, since the tab is already selected.
    if (index === $selectedWindowIdx) {
      if (fullDiffActive) dispatch('closeFullDiff');
      dispatch('showTerminal');
      return;
    }
    // Moving to ANOTHER tab leaves the view to that tab's own memory, so a tab
    // left on its notes comes back to them.
    selectWindow(index);
  }

  // Tab drag & drop reordering
  let draggingTabIndex: number | null = null;
  let dragOverTabIndex: number | null = null;
  let droppedTabWindowIdx: number | null = null;
  // Which side of the hovered tab the drop would land on.
  //
  // The marker used to be a border on the left of the target whichever way the
  // tab came from, so dragging rightwards pointed at the wrong gap: drop on
  // the tab after B and the line appeared before it.
  let dragOverAfter = false;

  function handleTabDragStart(e: DragEvent, arrayIdx: number) {
    draggingTabIndex = arrayIdx;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', String(arrayIdx));
    }
    // Any tab but the session's own can also be dropped on another session
    // in the sidebar. The own window is the session: it is not offered, so
    // the rows do not light up for a drop that could only be refused —
    // unless it is the only tab, which moves by merging its session (asked
    // first, since that ends the session).
    const win = windows[arrayIdx];
    const sess = get(selectedSession);
    if (win && sess && (isMovableTab(sess, win.Index) || isOnlyTab(sess, win.Index))) {
      beginTabDrag(e, { sessionId: sess.id, windowIdx: win.Index, projectId: get(activeProjectId), name: win.Name,
        onlyTab: isOnlyTab(sess, win.Index) });
    }
  }

  function handleTabDragEnd() {
    endTabDrag();
    draggingTabIndex = null;
    dragOverTabIndex = null;
    dragOverAfter = false;
  }

  function handleTabDragOver(e: DragEvent, arrayIdx: number) {
    if (draggingTabIndex === null) return;
    e.preventDefault();
    if (e.dataTransfer) {
      e.dataTransfer.dropEffect = 'move';
    }
    dragOverTabIndex = arrayIdx;
    // Past the middle means after it. Without this the line always sat on the
    // left, so it pointed at the wrong gap for half of every drag.
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
    dragOverAfter = e.clientX > box.left + box.width / 2;
  }

  function handleTabDragLeave(e: DragEvent, arrayIdx: number) {
    // Only when the cursor has actually left the tab.
    //
    // dragleave fires for every child as well — the status dot, the name, the
    // close button — so clearing on any of them made the marker flicker as the
    // cursor crossed a tab, and left it cleared under the cursor at the moment
    // of the drop. That is the "I let go and nothing happened".
    const leaving = e.currentTarget as HTMLElement;
    const entering = e.relatedTarget as Node | null;
    if (entering && leaving.contains(entering)) return;
    if (dragOverTabIndex === arrayIdx) {
      dragOverTabIndex = null;
    }
  }

  async function handleTabDrop(e: DragEvent, arrayIdx: number) {
    e.preventDefault();
    if (draggingTabIndex === null) {
      dragOverTabIndex = null;
      dragOverAfter = false;
      return;
    }
    const sessionId = get(selectedSessionId);
    if (!sessionId) {
      draggingTabIndex = null;
      dragOverTabIndex = null;
      dragOverAfter = false;
      return;
    }

    const fromPos = draggingTabIndex;
    // Where the marker was pointing, which is not always the tab under the
    // cursor: past its middle the drop belongs after it.
    let toPos = dragOverAfter ? arrayIdx + 1 : arrayIdx;
    // Removing the dragged tab first shifts everything after it down one, so
    // a target to its right has to come back by one to land where the line
    // was drawn.
    if (fromPos < toPos) toPos--;

    // Remember which window was dragged for flash animation
    const draggedWinIdx = windows[fromPos]?.Index;

    draggingTabIndex = null;
    dragOverTabIndex = null;
    dragOverAfter = false;

    if (fromPos === toPos) return;

    // Moved here first, before the backend is asked.
    //
    // The wait is not the write — it is the reload after it, which refreshes
    // every session's status, over the network for the ones on servers. The
    // bar used to sit unchanged for all of that, so the tab appeared in its
    // new place long after the mouse was released.
    //
    // The rearrangement is the same one the backend performs, so the reload
    // confirms what is already on screen instead of announcing it. If the
    // reorder fails, the saved order is put back.
    const previousOrder = windows;
    const rearranged = [...windows];
    const [moved] = rearranged.splice(fromPos, 1);
    rearranged.splice(toPos, 0, moved);
    windows = rearranged;

    // Marked before the wait, cleared after it however it ends: a failed
    // reorder that left the tab marked would look like one still in progress.
    movingTabWindowIdx = draggedWinIdx ?? null;
    try {
      await reorderTab(sessionId, fromPos, toPos);
      // Trigger flash on the moved tab
      droppedTabWindowIdx = draggedWinIdx;
      setTimeout(() => { droppedTabWindowIdx = null; }, 500);
    } catch (err) {
      console.error('Failed to reorder tab:', err);
      // Back to where it was: the tab is not in the order the backend holds,
      // and leaving it moved would show an order that does not exist.
      windows = previousOrder;
    } finally {
      movingTabWindowIdx = null;
    }
  }

  function handleTabContextMenu(e: MouseEvent, index: number, name: string) {
    e.preventDefault();
    e.stopPropagation();
    tabContextMenuX = e.clientX;
    tabContextMenuY = e.clientY;
    tabContextMenuIndex = index;
    tabContextMenuName = name;
    showTabContextMenu = true;
    // See SessionItem: contextmenu doesn't fire the click that closes menus.
    claimMenu(closeTabContextMenu);
  }

  function closeTabContextMenu() {
    showTabContextMenu = false;
    tabContextMenuIndex = null;
    releaseMenu(closeTabContextMenu);
  }

  function handleTabContextWindowClick() {
    if (showTabContextMenu) {
      closeTabContextMenu();
    }
  }

  /**
   * Put this tab on the quick-jump list.
   *
   * The tab menu as well as Alt+J, because the session's menu offers the same
   * thing for a session: one of them having it and the other not is the kind
   * of gap that makes a user hunt for a feature they have already seen.
   */
  function tabContextAddToQuickJump() {
    const windowIdx = tabContextMenuIndex;
    closeTabContextMenu();
    if (windowIdx === null || !$selectedSession) return;
    // Named where the naming dialog lives, so every route into the list asks
    // the same question the same way.
    window.dispatchEvent(new CustomEvent('quickjump:add',
      { detail: { sessionId: $selectedSession.id, windowIdx } }));
  }

  // Every tab but the session's own can leave it; see isMovableTab. So can
  // the only tab of a session, into another session (see isOnlyTab) — not
  // into a new one, which it already is.
  $: tabContextMenuOnlyTab = isOnlyTab($selectedSession, tabContextMenuIndex);
  $: tabContextMenuMovable = isMovableTab($selectedSession, tabContextMenuIndex) || tabContextMenuOnlyTab;

  let showViewOrderDialog = false;
  let viewOrderTarget = { sessionId: '', windowIdx: 0, name: '' };

  function tabContextViewOrder() {
    const windowIdx = tabContextMenuIndex;
    const name = tabContextMenuName;
    closeTabContextMenu();
    const sess = get(selectedSession);
    if (windowIdx === null || !sess) return;
    viewOrderTarget = { sessionId: sess.id, windowIdx, name };
    showViewOrderDialog = true;
  }

  function tabContextMoveToSession() {
    const windowIdx = tabContextMenuIndex;
    const name = tabContextMenuName;
    const onlyTab = tabContextMenuOnlyTab;
    closeTabContextMenu();
    const sess = get(selectedSession);
    if (windowIdx === null || !sess) return;
    moveTabTarget = { sessionId: sess.id, windowIdx, name, onlyTab };
    showMoveTabDialog = true;
  }

  function tabContextMoveToNewSession() {
    if (tabContextMenuOnlyTab) return;
    const windowIdx = tabContextMenuIndex;
    const name = tabContextMenuName;
    closeTabContextMenu();
    const sess = get(selectedSession);
    if (windowIdx === null || !sess) return;
    // Asked for the session's name, offered the tab's.
    askNewSessionFor(sess.id, windowIdx, name);
  }

  function tabContextRename() {
    if (tabContextMenuIndex !== null) {
      startTabRename(tabContextMenuIndex, tabContextMenuName);
    }
    closeTabContextMenu();
  }

  // Whether the context-menu'd tab currently hides its status line in the
  // session list (main window: session-level flag; tabs: their own flag).
  $: tabContextHidesStatus = (() => {
    if (tabContextMenuIndex === null || !$selectedSession) return false;
    const tab = ($tabStatuses[$selectedSession.id] || []).find(t => t.windowIdx === tabContextMenuIndex);
    if (tab) return !!tab.hideStatusLine;
    if (tabContextMenuIndex === 0) return !!$selectedSession.hideStatusLine;
    const fw = ($selectedSession.followedWindows || []).find((f: any) => f.index === tabContextMenuIndex);
    return !!(fw && fw.hide_status_line);
  })();

  // Per-tab palette submenu state
  let showTabThemeMenu = false;
  // Template-safe: no TS casts allowed in Svelte markup.
  $: tabPalettes = allPalettes((($settings as any).customTerminalThemes || []));
  // Which palette the context-menu'd tab currently uses (empty = inherit).
  $: currentTabTheme = (() => {
    if (tabContextMenuIndex === null || !$selectedSession) return '';
    const main = $selectedSession.mainWindowIndex ?? 0;
    if (tabContextMenuIndex === main) return $selectedSession.terminalTheme || '';
    const fw = ($selectedSession.followedWindows || []).find((f: any) => f.index === tabContextMenuIndex);
    return (fw as any)?.terminal_theme || '';
  })();

  // A tab only has its own size after a Ctrl+scroll; without one there is
  // nothing to reset, so the menu entry stays hidden.
  $: tabHasFontOverride = (() => {
    if (tabContextMenuIndex === null || !$selectedSession) return false;
    const main = $selectedSession.mainWindowIndex ?? 0;
    if (tabContextMenuIndex === main) return !!$selectedSession.terminalFontSize;
    const fw = ($selectedSession.followedWindows || [])
      .find((f: any) => f.index === tabContextMenuIndex);
    return !!(fw as any)?.terminal_font_size;
  })();

  // Whether the bar is hidden for the tab being shown, resolving tab → global
  // exactly as MainPanel does when it decides to render the bar.
  // Both bars resolve the same way; only the fields differ.
  function barHiddenHere(
    tabField: 'hideViewBar' | 'hideStatusBar',
    fwField: 'hide_view_bar' | 'hide_status_bar',
    termDefault: boolean,
    agentDefault: boolean,
    forIndex?: number | null,
  ): boolean {
    const sess = $selectedSession;
    if (!sess) return termDefault;
    const idx = forIndex ?? $selectedWindowIdx ?? 0;
    const main = sess.mainWindowIndex ?? 0;
    const fw = (sess.followedWindows || []).find((f: any) => f.index === idx);
    const tabState = idx === main ? (sess[tabField] || 0) : (fw?.[fwField] || 0);
    const agent = idx === main ? sess.agent : (fw?.agent || sess.agent);
    return resolveViewBarHidden(tabState, termDefault, agentDefault, agent);
  }

  // The menu acts on the tab that was right-clicked, which is not always the
  // selected one, so its labels have to read that tab's state.
  $: viewBarHiddenForMenu = barHiddenHere(
    'hideViewBar', 'hide_view_bar',
    $settings.hideViewBar, $settings.agentHideViewBar, tabContextMenuIndex);
  $: statusBarHiddenForMenu = barHiddenHere(
    'hideStatusBar', 'hide_status_bar',
    $settings.hideStatusBar, $settings.agentHideStatusBar, tabContextMenuIndex);

  async function toggleBarFromMenu(viewBar: boolean) {
    const idx = tabContextMenuIndex;
    const hidden = viewBar ? viewBarHiddenForMenu : statusBarHiddenForMenu;
    closeTabContextMenu();
    if (idx === null) return;
    await toggleBar(viewBar, hidden, idx);
  }

  // The buttons always set an explicit per-tab state rather than clearing it,
  // so one click does what it says even when the global setting disagrees.
  async function toggleBar(viewBar: boolean, currentlyHidden: boolean, forIndex?: number) {
    const sess = $selectedSession;
    if (!sess) return;
    const idx = forIndex ?? $selectedWindowIdx ?? 0;
    const next = currentlyHidden ? 2 : 1; // 2 = show, 1 = hide
    const projectId = get(activeProjectId);
    try {
      if (viewBar) {
        await App.SetTabViewBar(sess.id, idx, next, projectId);
      } else {
        await App.SetTabStatusBar(sess.id, idx, next, projectId);
      }
      if (projectId !== get(activeProjectId)) return;
      await loadSessions();
    } catch (e) {
      console.error('Toggle bar failed:', e);
    }
  }

  // Zero clears the override, so the tab follows the global setting again.
  function resetTabFontSize() {
    const idx = tabContextMenuIndex;
    const sessionId = $selectedSession?.id;
    closeTabContextMenu();
    if (idx === null || !sessionId) return;
    // Terminal.svelte owns the pool, so it does the work: saving alone would
    // leave the open pane rendering at the old size until it was recreated.
    window.dispatchEvent(new CustomEvent('terminal:reset-fontsize', {
      detail: { sessionId, windowIdx: idx },
    }));
  }

  async function setTabTheme(themeID: string) {
    const idx = tabContextMenuIndex;
    showTabThemeMenu = false;
    closeTabContextMenu();
    if (idx === null || !$selectedSession) return;
    const projectId = get(activeProjectId);
    const sessionId = $selectedSession.id;
    try {
      await App.SetTabTerminalTheme(sessionId, idx, themeID, projectId);
      if (projectId !== get(activeProjectId)) return;
      await loadSessions();
    } catch (e) {
      console.error('Set tab theme failed:', e);
    }
  }

  async function tabContextToggleStatusLine() {
    const idx = tabContextMenuIndex;
    const hidden = tabContextHidesStatus;
    closeTabContextMenu();
    if (idx === null || !$selectedSession) return;
    const projectId = get(activeProjectId);
    const sessionId = $selectedSession.id;
    try {
      await App.SetTabStatusLineVisibility(sessionId, idx, !hidden, projectId);
      if (projectId !== get(activeProjectId)) return;
      await loadSessions();
    } catch (e) {
      console.error('Toggle status line failed:', e);
    }
  }

  function tabContextSetColor() {
    if (tabContextMenuIndex !== null && $selectedSessionId) {
      const win = windows.find(w => w.Index === tabContextMenuIndex);
      if (win) {
        tabColorSessionId = $selectedSessionId;
        tabColorTarget = {
          Index: win.Index,
          Name: win.Name,
          TextColor: win.TextColor || '',
          BackgroundColor: win.BackgroundColor || ''
        };
        showTabColorDialog = true;
      }
    }
    closeTabContextMenu();
  }

  function handleTabColorApplied(event: CustomEvent<{ sessionId: string; index: number; textColor: string; backgroundColor: string }>) {
    const { sessionId, index, textColor, backgroundColor } = event.detail;
    if ($selectedSessionId === sessionId) {
      windows = windows.map(win => win.Index === index
        ? { ...win, TextColor: textColor, BackgroundColor: backgroundColor }
        : win);
    }

    // Keep the stopped-session representation in sync without waiting for the
    // next full reload. The backend remains the source of truth.
    sessions.update(items => items.map(sess => {
      if (sess.id !== sessionId) return sess;
      if (index === 0) {
        return { ...sess, tabTextColor: textColor, tabBackgroundColor: backgroundColor };
      }
      return {
        ...sess,
        followedWindows: (sess.followedWindows || []).map((fw: any) => fw.index === index
          ? { ...fw, text_color: textColor, background_color: backgroundColor }
          : fw)
      };
    }));
    tabColorTarget = null;
    tabColorSessionId = '';
  }

  function closeTabColor() {
    tabColorTarget = null;
    tabColorSessionId = '';
  }

  function tabStyle(win: session.WindowInfo): string {
    const styles: string[] = [];
    if (win.BackgroundColor) styles.push(`background: ${win.BackgroundColor}`);
    if (win.TextColor === 'auto' && win.BackgroundColor) {
      const hex = win.BackgroundColor.slice(1);
      const normalized = hex.length === 3 ? hex.split('').map(c => c + c).join('') : hex.slice(0, 6);
      if (/^[0-9a-fA-F]{6}$/.test(normalized)) {
        const r = parseInt(normalized.slice(0, 2), 16);
        const g = parseInt(normalized.slice(2, 4), 16);
        const b = parseInt(normalized.slice(4, 6), 16);
        styles.push(`color: ${(0.299 * r + 0.587 * g + 0.114 * b) / 255 > 0.55 ? '#111111' : '#FFFFFF'}`);
      }
    } else if (win.TextColor) {
      styles.push(`color: ${win.TextColor}`);
    }
    return styles.join('; ');
  }

  async function tabContextStop() {
    if (tabContextMenuIndex !== null && $selectedSessionId) {
      await stopTab($selectedSessionId, tabContextMenuIndex);
    }
    closeTabContextMenu();
  }

  async function tabContextDelete() {
    if (tabContextMenuIndex !== null && tabContextMenuIndex !== 0 && $selectedSessionId) {
      deleteTabTarget = { projectId: get(activeProjectId), sessionId: $selectedSessionId, windowIdx: tabContextMenuIndex };
      showDeleteTabConfirm = true;
    }
    closeTabContextMenu();
  }

  async function tabContextEditExtraArgs() {
    if (tabContextMenuIndex !== null && $selectedSessionId) {
      const generation = ++extraArgsGeneration;
      const target = { projectId: get(activeProjectId), sessionId: $selectedSessionId, windowIdx: tabContextMenuIndex, generation };
      try {
        const args = await App.GetExtraArgs(target.sessionId, target.windowIdx);
        if (generation !== extraArgsGeneration || $selectedSessionId !== target.sessionId ||
            $activeProjectId !== target.projectId) {
          closeTabContextMenu();
          return;
        }
        extraArgsValue = args || '';
        extraArgsTarget = target;
        showExtraArgsEditor = true;
      } catch (e) {
        console.error('Failed to get extra args:', e);
      }
    }
    closeTabContextMenu();
  }

  function tabContextSetRunCommand() {
    if (tabContextMenuIndex !== null && $selectedSessionId) {
      const generation = ++runCommandGeneration;
      runCommandValue = tabRunByIdx[tabContextMenuIndex]?.command ?? '';
      runCommandTarget = {
        projectId: get(activeProjectId), sessionId: $selectedSessionId,
        windowIdx: tabContextMenuIndex, generation,
      };
      showRunCommandEditor = true;
    }
    closeTabContextMenu();
  }

  async function saveRunCommand() {
    const target = runCommandTarget;
    if (!target || target.generation !== runCommandGeneration ||
        $selectedSessionId !== target.sessionId || $activeProjectId !== target.projectId) return;
    const submitted = runCommandValue.trim();
    try {
      await App.SetTabRunCommand(target.sessionId, target.windowIdx, submitted, target.projectId);
      if (target === runCommandTarget && target.generation === runCommandGeneration) {
        await loadSessions();
      }
    } catch (e) {
      if (target === runCommandTarget && target.generation === runCommandGeneration) {
        errorMessage = describeBackendError(e);
        errorToastRevision++;
        showErrorToast = true;
      }
    } finally {
      if (target === runCommandTarget && target.generation === runCommandGeneration) {
        showRunCommandEditor = false;
        runCommandTarget = null;
      }
    }
  }

  function cancelRunCommand() {
    runCommandGeneration++;
    showRunCommandEditor = false;
    runCommandTarget = null;
  }

  function handleRunCommandKeydown(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      void saveRunCommand();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      cancelRunCommand();
    }
  }

  async function saveExtraArgs() {
    const target = extraArgsTarget;
    if (!target || target.generation !== extraArgsGeneration || $selectedSessionId !== target.sessionId ||
        $activeProjectId !== target.projectId) return;
    const submitted = extraArgsValue.trim();
    try {
      await App.SetExtraArgs(target.sessionId, target.windowIdx, submitted, target.projectId);
    } catch (e) {
      // Cancelling and reopening the editor while this request is pending
      // creates a different operation. A late error from the old save must not
      // overwrite that replacement cycle's UI.
      if (target === extraArgsTarget && target.generation === extraArgsGeneration) {
        console.error('Failed to save extra args:', e);
        errorMessage = $t('tabBar.extraArgsFailed', { error: describeBackendError(e) });
        errorToastRevision++;
        showErrorToast = true;
      }
    } finally {
      // Never close a newer editor. The old implementation did this
      // unconditionally after await, discarding whatever had been typed after
      // an Escape/reopen sequence.
      if (target === extraArgsTarget && target.generation === extraArgsGeneration) {
        showExtraArgsEditor = false;
        extraArgsTarget = null;
      }
    }
  }

  function cancelExtraArgs() {
    extraArgsGeneration++;
    showExtraArgsEditor = false;
    extraArgsTarget = null;
  }

  function handleExtraArgsKeydown(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      saveExtraArgs();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      cancelExtraArgs();
    }
  }

  function confirmDeleteTab() {
    const target = deleteTabTarget;
    deleteTabTarget = null;
    if (target && $selectedSessionId === target.sessionId && $activeProjectId === target.projectId) {
      afterUnsavedChanges(() => { void deleteCapturedTab(target); });
    }
    focusTerminal();
  }

  async function deleteCapturedTab(target: { projectId: string; sessionId: string; windowIdx: number }) {
    if (target.projectId !== get(activeProjectId)) return;
    try {
      await deleteTab(target.sessionId, target.windowIdx);
      // Force refresh window list immediately, but never install the result
      // over a session selected while the discard prompt or deletion awaited.
      if ($selectedSessionId === target.sessionId) {
        await loadWindowsForSession(target.sessionId, currentSessionStatus, visible, target.projectId);
      }
    } catch (e) {
      errorMessage = $t('tabBar.deleteTabFailed', { error: describeBackendError(e) });
      errorToastRevision++;
      showErrorToast = true;
    }
  }

  async function startTabRename(index: number, currentName: string) {
    if (!$selectedSessionId) return;
    const generation = ++renameGeneration;
    renameTarget = { projectId: get(activeProjectId), sessionId: $selectedSessionId, windowIdx: index, generation };
    renamingTabIndex = index;
    tabRenameValue = currentName;
    await tick();
    if (generation !== renameGeneration || renameTarget?.generation !== generation) return;
    tabRenameInput?.focus();
    tabRenameInput?.select();
  }

  async function confirmTabRename() {
    const target = renameTarget;
    if (!target || target.generation !== renameGeneration || renamingTabIndex === null || target.windowIdx !== renamingTabIndex) return;
    const trimmed = tabRenameValue.trim();
    if (trimmed && $selectedSessionId === target.sessionId && $activeProjectId === target.projectId) {
      const win = windows.find(w => w.Index === target.windowIdx);
      if (win && trimmed !== win.Name) {
        await renameTab(target.sessionId, target.windowIdx, trimmed);
        // Update local windows list
        if (target === renameTarget && target.generation === renameGeneration &&
            $selectedSessionId === target.sessionId && $activeProjectId === target.projectId) {
          windows = windows.map(w =>
            w.Index === target.windowIdx ? { ...w, Name: trimmed } : w
          );
        }
      }
    }
    if (target === renameTarget && target.generation === renameGeneration) {
      renamingTabIndex = null;
      renameTarget = null;
    }
  }

  function cancelTabRename() {
    renameGeneration++;
    renamingTabIndex = null;
    renameTarget = null;
  }

  function handleTabRenameKeydown(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key === 'Enter') {
      e.preventDefault();
      confirmTabRename();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      cancelTabRename();
    }
  }

  function handleNewTab() {
    if (!$selectedSessionId) return;
    newTabSessionId = $selectedSessionId;
    showNewTabDialog = true;
  }

  function closeNewTabTarget() {
    newTabSessionId = '';
  }

  function closeQuickTerminalTarget() {
    quickTerminalSessionId = '';
  }

  function getAgentColor(agent: string): string {
    const colors: Record<string, string> = {
      claude: 'var(--accent-light)',
      // Fuchsia rather than anything from the icon itself: the blue that
      // carries most of the icon's area is four degrees from Gemini's
      // #60a5fa, and two tabs side by side were indistinguishable.
      antigravity: '#e879f9',
      gemini: '#60a5fa',
      aider: '#4ade80',
      codex: '#fbbf24',
      // Indigo rather than another blue: Gemini already holds #60a5fa, and two
      // tabs side by side were telling them apart by nothing.
      cursor: '#818cf8',
      amazonq: '#f87171',
      opencode: '#22d3ee',
      terminal: '#9ca3af',
    };
    return colors[agent?.toLowerCase()] || '#9ca3af';
  }

  // Whether the selected tab is stopped, and so shows play rather than stop.
  //
  // Read from tmux first, via the window list's Dead flag. The stored `stopped`
  // field only records a stop the app performed; a shell exited with Ctrl+D
  // leaves it untouched, so the button went on offering to stop a tab whose
  // pane was already dead.
  $: currentTabStopped = (() => {
    if (!$selectedSession || $selectedSession.status !== 'running') return false;
    const winIdx = $selectedWindowIdx;
    const live = windows.find(w => w.Index === winIdx);
    if (live?.Dead) return true;
    if (winIdx === 0) return ($selectedSession as any).mainWindowStopped || false;
    const fw = $selectedSession.followedWindows?.find(w => w.index === winIdx);
    return fw?.stopped || false;
  })();

  // Whether the tab on screen can be resumed.
  //
  // The TAB's agent, not the session's: a Codex tab inside a Claude session has
  // its own. handleResume already picks the tab's agent to decide which
  // conversations to list — the button offering the action was still asking the
  // session, so the two could disagree about whether resuming is possible.
  $: agentSupportsResume = (() => {
    if (!$selectedSession) return false;
    const winIdx = $selectedWindowIdx ?? 0;
    let agent = $selectedSession.agent;
    if (winIdx !== 0) {
      const fw = $selectedSession.followedWindows?.find((f: any) => f.index === winIdx);
      if (fw?.agent) agent = fw.agent;
    }
    const agentConfig = $agents.find(a => a.type === agent);
    return agentConfig?.supportsResume || false;
  })();

  function handleResume() {
    if (!$selectedSession) return;
    dispatch('requestResume');
  }

  async function handleStartStop() {
    if (!$selectedSession) return;
    if (currentTabStopped) {
      // Several tabs stopped: ask whether only this one or a chosen set.
      const tabs = stoppedTabs($selectedSession, windows, $selectedWindowIdx);
      if (needsQuestion($selectedSession, tabs) === 'running') {
        dispatch('requestStart', { tabs });
        return;
      }
      // Restart just this stopped tab
      try {
        await restartTab($selectedSession.id, $selectedWindowIdx);
      } catch (e) {
        console.error('Restart tab failed:', e);
        errorMessage = $t('tabBar.restartTabFailed', { error: describeBackendError(e) });
        errorToastRevision++;
        showErrorToast = true;
      }
    } else if ($selectedSession.status === 'running') {
      // Show stop dialog so user can choose: stop tab or entire session
      dispatch('requestStop');
    } else {
      try {
        // Dispatch event to parent to show start dialog (if has tabs)
        dispatch('requestStart');
      } catch (e) {
        console.error('Start failed:', e);
        errorMessage = $t('tabBar.startSessionFailed', { error: describeBackendError(e) });
        errorToastRevision++;
        showErrorToast = true;
      }
    }
  }

  function handleDelete() {
    if (!$selectedSession) return;
    deleteSessionTarget = { projectId: get(activeProjectId), sessionId: $selectedSession.id, name: $selectedSession.name };
    showDeleteConfirm = true;
  }

  async function handleRefresh() {
    if (!$selectedSession) return;
    const projectId = get(activeProjectId);
    const sessionId = $selectedSession.id;
    const windowIdx = $selectedWindowIdx;
    try {
      await App.RefreshWindow(sessionId, windowIdx, projectId);
      if (projectId !== get(activeProjectId)) return;
      focusTerminal();
    } catch (e) {
      errorMessage = $t('tabBar.refreshFailed', { error: describeBackendError(e) });
      errorToastRevision++;
      showErrorToast = true;
    }
  }

  function confirmDelete() {
    const target = deleteSessionTarget;
    deleteSessionTarget = null;
    if (!target || $selectedSessionId !== target.sessionId || $activeProjectId !== target.projectId) return;
    afterUnsavedChanges(() => { void deleteCapturedSession(target); });
  }

  async function deleteCapturedSession(target: { projectId: string; sessionId: string; name: string }) {
    if (target.projectId !== get(activeProjectId)) return;
    try {
      await deleteSession(target.sessionId);
    } catch (e) {
      errorMessage = $t('tabBar.deleteSessionFailed', { error: describeBackendError(e) });
      errorToastRevision++;
      showErrorToast = true;
    }
  }

  function cancelSessionDelete() {
    deleteSessionTarget = null;
  }

  function cancelTabDelete() {
    deleteTabTarget = null;
  }

  $: if (deleteSessionTarget && ($selectedSessionId !== deleteSessionTarget.sessionId || $activeProjectId !== deleteSessionTarget.projectId)) {
    showDeleteConfirm = false;
    cancelSessionDelete();
  }
  $: if (deleteTabTarget && ($selectedSessionId !== deleteTabTarget.sessionId || $activeProjectId !== deleteTabTarget.projectId)) {
    showDeleteTabConfirm = false;
    cancelTabDelete();
  }
  $: if (runCommandTarget && ($selectedSessionId !== runCommandTarget.sessionId || $activeProjectId !== runCommandTarget.projectId)) {
    cancelRunCommand();
  }
  $: if (stopRunnerTarget && ($selectedSessionId !== stopRunnerTarget.sessionId || $activeProjectId !== stopRunnerTarget.projectId)) {
    showStopRunnerConfirm = false;
    stopRunnerTarget = null;
  }
  $: if (extraArgsTarget && ($selectedSessionId !== extraArgsTarget.sessionId || $activeProjectId !== extraArgsTarget.projectId)) {
    cancelExtraArgs();
  }
  $: if (renameTarget && ($selectedSessionId !== renameTarget.sessionId || $activeProjectId !== renameTarget.projectId)) {
    cancelTabRename();
  }
  $: if (tabColorSessionId && $selectedSessionId !== tabColorSessionId) {
    showTabColorDialog = false;
    closeTabColor();
  }
  $: if (newTabSessionId && $selectedSessionId !== newTabSessionId) {
    showNewTabDialog = false;
    closeNewTabTarget();
  }
  $: if (quickTerminalSessionId && $selectedSessionId !== quickTerminalSessionId) {
    showQuickTerminalDialog = false;
    closeQuickTerminalTarget();
  }

  function handleColorClick() {
    dispatch('openColorDialog');
  }

  async function handleFavoriteClick() {
    if (!$selectedSession) return;
    await toggleFavorite($selectedSession.id);
  }

  // Which tabs hide their status line in the session list — for the small
  // eye-off badge on the tab header. Reactive map (not a plain function) so
  // store updates re-render it.
  // Which server each tab runs on, empty for a tab on this computer.
  //
  // A tab can sit on a server while its session runs here, and where it runs
  // changes what typing into it does and which machine's files it touches —
  // so the bar says so, unless the user has turned the marker off.
  $: tabServerByIdx = (() => {
    const m: Record<number, string> = {};
    if (!$selectedSession) return m;
    const sessionServer = ($selectedSession as any).serverName || '';
    const perTab = ($selectedSession as any).tabServerNames || {};
    for (const fw of ($selectedSession.followedWindows || [])) {
      // A tab pinned to a server is named by the backend; one that simply
      // follows its session takes the session's machine.
      m[fw.index] = perTab[fw.index] || sessionServer;
    }
    return m;
  })();

  $: tabHidesStatusByIdx = (() => {
    const m: Record<number, boolean> = {};
    if (!$selectedSession) return m;
    for (const tabStatus of ($tabStatuses[$selectedSession.id] || [])) {
      m[tabStatus.windowIdx] = !!tabStatus.hideStatusLine;
    }
    for (const fw of ($selectedSession.followedWindows || [])) {
      if (!(fw.index in m)) m[fw.index] = !!(fw as any).hide_status_line;
    }
    if (!(0 in m)) m[0] = !!$selectedSession.hideStatusLine;
    return m;
  })();

  // Takes the session rather than reading the store, so the badge follows a
  // session whose arguments changed — from the markup Svelte only sees this
  // function's arguments, never what it reads inside.
  function hasExtraArgs(winIndex: number, sess: Session | null): boolean {
    if (!sess) return false;
    if (winIndex === 0) return !!sess.extraArgs;
    const fw = sess.followedWindows?.find(w => w.index === winIndex);
    return !!(fw?.extra_args);
  }

  export let fullDiffActive = false;
  export let activeView: 'terminal' | 'diff' | 'notes' | 'tasks' | 'browser' | 'prs' | 'issues' = 'terminal';

  // Not the agent type: a plain terminal opened inside a repository still has
  // changes worth reviewing, while a Claude session in a scratch folder has
  // none. What matters is whether git has anything to say.
  // The diff's own guard moved with its button, to MainPanel: it is keyed on
  // the TAB's directory now, and this component only knows the session's.
</script>

{#if $selectedSessionId}
  <div class="tab-bar">
    {#if windows.length > 0}
      <div class="tabs-container">
        {#each windows as win, winArrayIdx (win.Index)}
          <!-- Active regardless of the diff: the diff is a view OF this tab,
               not somewhere else. The old exclusion dates from when the diff
               was a tab in this bar, competing for the same highlight; it lives
               in the view bar now, so leaving the tab unmarked merely hid which
               tab the diff belonged to. -->
          <button
            class="tab"
            title={renamingTabIndex === win.Index ? undefined : win.Name}
            class:active={$selectedWindowIdx === win.Index}
            class:dead={win.Dead}
            class:stopped={currentSessionStatus !== 'running'}
            class:tab-dragging={draggingTabIndex === winArrayIdx}
            class:tab-drop-before={dragOverTabIndex === winArrayIdx && !dragOverAfter}
            class:tab-drop-after={dragOverTabIndex === winArrayIdx && dragOverAfter}
            class:tab-dropped={droppedTabWindowIdx === win.Index}
            class:tab-moving={movingTabWindowIdx === win.Index}
            style={tabStyle(win)}
            draggable={true}
            on:click={() => { if (renamingTabIndex === null) handleTabClick(win.Index); }}
            on:contextmenu={(e) => handleTabContextMenu(e, win.Index, win.Name)}
            on:dragstart={(e) => handleTabDragStart(e, winArrayIdx)}
            on:dragend={handleTabDragEnd}
            on:dragover={(e) => handleTabDragOver(e, winArrayIdx)}
            on:dragleave={(e) => handleTabDragLeave(e, winArrayIdx)}
            on:drop={(e) => handleTabDrop(e, winArrayIdx)}
          >
            <span class="tab-indicator" style="background: {getAgentColor(win.Agent)}"></span>
            {#if tabRunByIdx[win.Index]}
              <!-- A span, not a button: this sits inside the tab's own
                   button, and a button inside a button is invalid HTML that
                   browsers resolve by dropping one of them. stopPropagation
                   keeps ▶/■ from also selecting the tab. -->
              <span
                class="tab-run-btn"
                class:running={tabRunByIdx[win.Index].state === 'running'}
                class:failed={tabRunByIdx[win.Index].state === 'failed'}
                role="button"
                tabindex="-1"
                aria-label={tabRunByIdx[win.Index].state === 'running'
                  ? $t('runner.stopTitle', { command: tabRunByIdx[win.Index].command })
                  : $t('runner.startTitle', { command: tabRunByIdx[win.Index].command })}
                title={tabRunByIdx[win.Index].state === 'running'
                  ? $t('runner.stopTitle', { command: tabRunByIdx[win.Index].command })
                  : tabRunByIdx[win.Index].state === 'failed'
                    ? $t('runner.failedTitle', { command: tabRunByIdx[win.Index].command })
                    : $t('runner.startTitle', { command: tabRunByIdx[win.Index].command })}
                on:click|stopPropagation={() => toggleRunner(win.Index)}
                on:keydown|stopPropagation={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); void toggleRunner(win.Index); }
                }}
              >
                {#if runnerBusyIdx === win.Index}
                  <span class="runner-spin">◌</span>
                {:else if tabRunByIdx[win.Index].state === 'running'}
                  ■
                {:else}
                  ▶
                {/if}
              </span>
            {/if}
            {#if currentSessionStatus === 'running' && !win.Dead && tabActivityByIdx[win.Index] && tabActivityByIdx[win.Index] !== 'idle'}
              <!-- Live per-tab status dot: orange = busy, cyan = waiting input -->
              <span class="tab-status-dot" title={tabActivityByIdx[win.Index] === 'waiting' ? 'Bemenetre vár' : 'Dolgozik'}>
                <StatusIndicator status="running" activity={tabActivityByIdx[win.Index]} size="sm" />
              </span>
            {/if}
            <AgentIcon agent={win.Agent} size="sm" />
            {#if renamingTabIndex === win.Index}
              <!-- svelte-ignore a11y-autofocus -->
              <input
                class="tab-rename-input"
                type="text"
                bind:this={tabRenameInput}
                bind:value={tabRenameValue}
                on:keydown={handleTabRenameKeydown}
                on:blur={confirmTabRename}
                on:click|stopPropagation
              />
            {:else}
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <span class="tab-name" on:dblclick|stopPropagation={() => startTabRename(win.Index, win.Name)}>{win.Name}</span>
            {/if}
            {#if currentSessionStatus === 'running' && !win.Dead && tabUpdateByIdx[win.Index] && !$settings.hideTabUpdateBadge}
              <span class="tab-update-badge {updateBadge(tabUpdateByIdx[win.Index])}"
                title={updateTooltip(tabUpdateByIdx[win.Index], getAgentName(win.Agent)).map((m) => $t(m.key, m.params)).join('\n')}>&#8593;</span>
            {/if}
            {#if tabServerByIdx[win.Index] && !$settings.hideRemoteBadge}
              <span
                class="tab-remote-badge"
                title={$t('servers.onServer').replace('{server}', tabServerByIdx[win.Index])}
              >
                <svg width="12" height="12" viewBox="-1 -1 26 26" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M18 10h-1.26A8 8 0 1 0 9 20h9a5 5 0 0 0 0-10z"/>
                </svg>
              </span>
            {/if}
            {#if $duplicateTabs.has(duplicateTabKey($selectedSessionId || '', win.Index))}
              <span class="tab-duplicate-badge" data-duplicate
                title={$t('conversations.duplicateTab', { places: ($duplicateTabs.get(duplicateTabKey($selectedSessionId || '', win.Index)) || [])
                  .map((place) => place || $t('conversations.outsideApp')).join(', ') })}>⚠</span>
            {/if}
            {#if tabHidesStatusByIdx[win.Index]}
              <span class="tab-nostatus-badge" title={$t('tabBar.statusHiddenBadge')}>
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/>
                  <line x1="1" y1="1" x2="23" y2="23"/>
                </svg>
              </span>
            {/if}
            {#if win.Dead}
              <span class="tab-dead">
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="12" cy="12" r="10"/>
                  <line x1="15" y1="9" x2="9" y2="15"/>
                  <line x1="9" y1="9" x2="15" y2="15"/>
                </svg>
              </span>
            {/if}
            {#if hasExtraArgs(win.Index, $selectedSession)}
              <span class="tab-extra-args-badge" title={$t('tabBar.editExtraArgs')}>
                <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5">
                  <polyline points="4 17 10 11 4 5"/>
                  <line x1="12" y1="19" x2="20" y2="19"/>
                </svg>
              </span>
            {/if}
          </button>
        {/each}
      </div>
    {:else}
      <div class="tabs-container"></div>
    {/if}

    {#if showTabContextMenu}
      <div
        class="tab-context-menu"
        style="left: {tabContextMenuX}px; top: {tabContextMenuY}px"
        on:click|stopPropagation
      >
        <button class="tab-context-menu-item" on:click={tabContextRename}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/>
            <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/>
          </svg>
          {$t('tabBar.rename')}
        </button>
        <button class="tab-context-menu-item" on:click={tabContextAddToQuickJump}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="13 17 18 12 13 7"/><polyline points="6 17 11 12 6 7"/>
          </svg>
          {$t('tabBar.addToQuickJump')}
        </button>
        <button class="tab-context-menu-item" on:click={tabContextSetColor}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M12 22a1 1 0 0 0 0-20 10 10 0 0 0 0 20z"/>
            <circle cx="7.5" cy="10.5" r="1" fill="currentColor" stroke="none"/>
            <circle cx="10.5" cy="6.5" r="1" fill="currentColor" stroke="none"/>
            <circle cx="15.5" cy="7.5" r="1" fill="currentColor" stroke="none"/>
            <circle cx="16.5" cy="12.5" r="1" fill="currentColor" stroke="none"/>
          </svg>
          {$t('tabBar.setTabColor')}
        </button>
        <button class="tab-context-menu-item" on:click={tabContextToggleStatusLine}>
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            {#if tabContextHidesStatus}
              <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/>
            {:else}
              <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/><line x1="1" y1="1" x2="23" y2="23"/>
            {/if}
          </svg>
          {tabContextHidesStatus ? $t('tabBar.showStatusLine') : $t('tabBar.hideStatusLine')}
        </button>
        <div class="tab-theme-wrap">
          <button class="tab-context-menu-item" on:click|stopPropagation={() => showTabThemeMenu = !showTabThemeMenu}>
            <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <circle cx="13.5" cy="6.5" r="1"/><circle cx="17.5" cy="10.5" r="1"/>
              <circle cx="8.5" cy="7.5" r="1"/><circle cx="6.5" cy="12.5" r="1"/>
              <path d="M12 2a10 10 0 1 0 0 20 2 2 0 0 0 2-2v-1a2 2 0 0 1 2-2h1a4 4 0 0 0 4-4 10 10 0 0 0-9-11z"/>
            </svg>
            {$t('tabBar.tabPalette')}
          </button>
          {#if showTabThemeMenu}
            <div class="tab-theme-list">
              <PalettePicker
                compact
                palettes={tabPalettes}
                value={currentTabTheme}
                inheritLabel={$t('settings.themeInherit')}
                on:change={(e) => setTabTheme(e.detail)}
              />
            </div>
          {/if}
        </div>
        <!-- Always listed, disabled when there is nothing to reset: hiding it
             made the entry impossible to find when you needed it, since you
             cannot tell from the menu whether the tab has its own size. -->
        <button
          class="tab-context-menu-item"
          class:disabled={!tabHasFontOverride}
          disabled={!tabHasFontOverride}
          on:click={resetTabFontSize}
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M3 7v6h6"/>
            <path d="M3.51 13a9 9 0 1 0 2.13-9.36L3 7"/>
          </svg>
          {$t('tabBar.resetFontSize')}
        </button>
        <!-- Not on the session's own tab: that one is the agent's, and a
             second command wanting the same pane has nowhere to go. -->
        {#if tabContextMenuIndex !== null && tabContextMenuIndex !== 0}
          <button class="tab-context-menu-item" on:click={tabContextSetRunCommand}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polygon points="5 3 19 12 5 21 5 3"/>
            </svg>
            {tabRunByIdx[tabContextMenuIndex] ? $t('runner.editCommand') : $t('runner.setCommand')}
          </button>
        {/if}
        {#if tabContextMenuIndex !== null && windows.find(w => w.Index === tabContextMenuIndex)?.Agent !== 'terminal' && windows.find(w => w.Index === tabContextMenuIndex)?.Agent !== 'custom'}
          <button class="tab-context-menu-item" on:click={tabContextEditExtraArgs}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="4 17 10 11 4 5"/>
              <line x1="12" y1="19" x2="20" y2="19"/>
            </svg>
            {$t('tabBar.editExtraArgs')}
          </button>
        {/if}
        <!-- Chrome toggles, kept together at the end: they change what the
             window looks like rather than what the tab does. -->
        <button class="tab-context-menu-item" on:click={() => toggleBarFromMenu(true)}>
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <rect x="3" y="4" width="18" height="4" rx="1"/>
            <line x1="3" y1="12" x2="21" y2="12"/>
            <line x1="3" y1="17" x2="21" y2="17"/>
          </svg>
          {viewBarHiddenForMenu ? $t('tabBar.showViewBar') : $t('tabBar.hideViewBar')}
        </button>
        <button class="tab-context-menu-item" on:click={() => toggleBarFromMenu(false)}>
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="3" y1="7" x2="21" y2="7"/>
            <line x1="3" y1="12" x2="21" y2="12"/>
            <rect x="3" y="16" width="18" height="4" rx="1"/>
          </svg>
          {statusBarHiddenForMenu ? $t('tabBar.showStatusBar') : $t('tabBar.hideStatusBar')}
        </button>
        <button class="tab-context-menu-item" data-menu-action="view-order" on:click={tabContextViewOrder}>
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M7 4v16M7 20l-3-3M7 20l3-3"/>
            <path d="M17 20V4M17 4l-3 3M17 4l3 3"/>
          </svg>
          {$t('viewOrder.menuItem')}
        </button>
        {#if tabContextMenuMovable}
          <button class="tab-context-menu-item" data-menu-action="move-to-session" on:click={tabContextMoveToSession}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="3" y="4" width="18" height="16" rx="2"/>
              <path d="M9 12h8"/>
              <polyline points="14 9 17 12 14 15"/>
            </svg>
            {$t('tabBar.moveToSession')}
          </button>
          <!-- Shown but inert for the only tab: it is a session of its own
               already, and the reason is its tooltip. -->
          <button
            class="tab-context-menu-item"
            class:disabled={tabContextMenuOnlyTab}
            aria-disabled={tabContextMenuOnlyTab}
            title={tabContextMenuOnlyTab ? $t('error.tabSplitOnlyTab') : undefined}
            data-menu-action="move-to-new-session"
            on:click={tabContextMoveToNewSession}
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="3" y="4" width="18" height="16" rx="2"/>
              <line x1="12" y1="9" x2="12" y2="15"/>
              <line x1="9" y1="12" x2="15" y2="12"/>
            </svg>
            {$t('tabBar.moveToNewSession')}
          </button>
        {/if}
        {#if currentSessionStatus === 'running' && tabContextMenuIndex !== null && !windows.find(w => w.Index === tabContextMenuIndex)?.Dead}
          <button class="tab-context-menu-item" on:click={tabContextStop}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <rect x="6" y="6" width="12" height="12" rx="1"/>
            </svg>
            {$t('tabBar.stopTab')}
          </button>
        {/if}
        {#if tabContextMenuIndex !== 0}
          <button class="tab-context-menu-item delete" on:click={tabContextDelete}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="3 6 5 6 21 6"/>
              <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>
            </svg>
            {$t('tabBar.deleteTab')}
          </button>
        {/if}
      </div>
    {/if}

    <!-- Diff only exists inside a git repository; elsewhere the tab could only
         ever report "not a git repository". -->
    <!-- The diff moved to the view bar, beside Files.
         It belongs with the views rather than the tabs: a tab is a place the
         session runs, and the diff is a way of looking at one — and since a tab
         can be opened in its own directory, one session can hold several, each
         with a different diff. Here it sat a level above the thing it
         described. -->

    <!-- Spacer to push controls to right -->
    <div class="tab-spacer"></div>

    <!-- Session Controls -->
    <div class="session-controls">
      <!-- Add Tab Button (only for running sessions) -->
      {#if $selectedSession?.status === 'running'}
        <button class="control-btn add-tab" on:click={handleNewTab} title={$t('tabBar.newTab')}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <line x1="12" y1="5" x2="12" y2="19"/>
            <line x1="5" y1="12" x2="19" y2="12"/>
          </svg>
        </button>

        <div class="control-divider"></div>
      {/if}

      <!-- Start/Stop -->
      <button
        class="control-btn {currentTabStopped ? 'start' : ($selectedSession?.status === 'running' ? 'stop' : 'start')}"
        on:click={handleStartStop}
        title={currentTabStopped ? $t('tabBar.startSession') : ($selectedSession?.status === 'running' ? $t('tabBar.stopSession') : $t('tabBar.startSession'))}
      >
        {#if $selectedSession?.status === 'running' && !currentTabStopped}
          <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
            <rect x="6" y="6" width="12" height="12" rx="1"/>
          </svg>
        {:else}
          <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
            <path d="M8 5v14l11-7z"/>
          </svg>
        {/if}
      </button>

      <!-- Resume (for any session/tab with resume support) -->
      {#if agentSupportsResume}
        <button
          class="control-btn resume"
          on:click={handleResume}
          title={$t('tabBar.resumeConversation')}
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M1 4v6h6"/>
            <path d="M3.51 15a9 9 0 1 0 2.13-9.36L1 10"/>
          </svg>
        </button>
      {/if}

      <!-- Refresh (redraw tmux pane to fix rendering glitches) -->
      {#if $selectedSession?.status === 'running' && !currentTabStopped}
        <button
          class="control-btn refresh"
          on:click={handleRefresh}
          title={$t('tabBar.refreshWindow')}
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <polyline points="23 4 23 10 17 10"/>
            <polyline points="1 20 1 14 7 14"/>
            <path d="M3.51 9a9 9 0 0114.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0020.49 15"/>
          </svg>
        </button>
      {/if}

      <!-- Delete -->
      <button class="control-btn delete" on:click={handleDelete} title={$t('tabBar.deleteSession')}>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <path d="M3 6h18M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/>
        </svg>
      </button>

      <!-- Favorite -->
      <button
        class="control-btn favorite"
        class:active={$selectedSession?.favorite}
        on:click={handleFavoriteClick}
        title={$selectedSession?.favorite ? $t('tabBar.removeFromFavorites') : $t('tabBar.addToFavorites')}
      >
        <svg width="14" height="14" viewBox="0 0 24 24" fill={$selectedSession?.favorite ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2">
          <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/>
        </svg>
      </button>

      <!-- Colour. Also in the session's context menu in the sidebar, which is
           the more logical home for a session-level setting — but a menu on
           its own is easy to never find, so the button stays. -->
      <button class="control-btn color" on:click={handleColorClick} title={$t('tabBar.setSessionColor')}>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
          <circle cx="12" cy="12" r="10"/>
          <circle cx="12" cy="12" r="3" fill="currentColor"/>
        </svg>
      </button>

      <!-- Dictation -->
      {#if dictationEnabled}
        <div class="dictation-wrapper">
          {#if streamingMode && dictationListening && !fieldWithoutPanel}
            <div class="dictation-buffer" class:dragging={isDragging} class:resizing={isResizing} class:live-preview={!bufferMode} bind:this={bufferPanel} style={bufferPanelStyle}>
              <!-- svelte-ignore a11y-no-noninteractive-element-interactions -->
              <div class="buffer-header" role="banner" on:mousedown={onHeaderMousedown}>
                <span class="buffer-title">{bufferMode ? $t('tabBar.dictationBuffer') : $t('tabBar.livePreview')}</span>
                <button class="buffer-close" on:click={closeDictationPanel} title={$t('tabBar.closeDictation')}>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                    <line x1="18" y1="6" x2="6" y2="18"/>
                    <line x1="6" y1="6" x2="18" y2="18"/>
                  </svg>
                </button>
              </div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div
                class="buffer-editor"
                contenteditable={bufferMode && !bufferBusy ? 'true' : 'false'}
                bind:this={bufferEditor}
                on:keydown={bufferMode ? handleBufferKeydown : undefined}
                on:keyup={bufferMode ? handleBufferKeyup : undefined}
                on:beforeinput={bufferMode ? handleBeforeInput : undefined}
                on:input={bufferMode ? onEditorInput : undefined}
              ></div>
              {#if bufferMode}
              <div class="buffer-actions">
                <div class="buffer-left-actions">
                  <span class="buffer-hint">{$t('tabBar.bufferHint')}</span>
                  <div class="buffer-toggles">
                    <button class="buffer-setting-toggle" class:active={bufferCloseOnSend} title={$t('tabBar.closeAfterSendTitle')} on:click={async () => {
                        bufferCloseOnSend = !bufferCloseOnSend;
                        try {
                          const settings = await DictationService.GetDictationSettings();
                          settings.bufferCloseOnSend = bufferCloseOnSend;
                          await DictationService.SetDictationSettings(JSON.stringify(settings));
                        } catch (_) {}
                      }}>
                      <span class="mini-toggle-track"><span class="mini-toggle-thumb"></span></span>
                      <span class="buffer-toggle-label">{$t('tabBar.closeAfterSend')}</span>
                    </button>
                    <!-- Beside the send button, because that is where the decision is
                         made: dictation comes back close but not always right, and
                         this leaves the words where they can still be fixed. -->
                    <button class="buffer-setting-toggle" class:active={bufferSendWithoutEnter} title={$t('tabBar.sendWithoutEnterTitle')} on:click={toggleSendWithoutEnter}>
                      <span class="mini-toggle-track"><span class="mini-toggle-thumb"></span></span>
                      <span class="buffer-toggle-label">{$t('tabBar.sendWithoutEnter')}</span>
                    </button>
                  </div>
                </div>
                <div class="buffer-btn-group">
                  <button class="buffer-btn trash" on:click={clearBuffer} title={$t('tabBar.clearText')} disabled={bufferBusy}>
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                      <path d="M3 6h18M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/>
                    </svg>
                  </button>
                  <button class="buffer-btn send" on:click={sendBuffer} title={dictationIntoField ? $t('tabBar.sendToField') : $t('tabBar.sendToTerminal')} disabled={!bufferText.trim() || bufferBusy}>
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                      <line x1="22" y1="2" x2="11" y2="13"/>
                      <polygon points="22 2 15 22 11 13 2 9 22 2"/>
                    </svg>
                    {$t('tabBar.send')}
                  </button>
                </div>
              </div>
              {/if}
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-edge n" on:mousedown={onEdgeMousedown('n')}></div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-edge s" on:mousedown={onEdgeMousedown('s')}></div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-edge e" on:mousedown={onEdgeMousedown('e')}></div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-edge w" on:mousedown={onEdgeMousedown('w')}></div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-corner nw" on:mousedown={onEdgeMousedown('nw')}></div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-corner ne" on:mousedown={onEdgeMousedown('ne')}></div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-corner sw" on:mousedown={onEdgeMousedown('sw')}></div>
              <!-- svelte-ignore a11y-no-static-element-interactions -->
              <div class="resize-corner se" on:mousedown={onEdgeMousedown('se')}></div>
            </div>
          {:else if interimText}
            <div class="interim-overlay">
              <span class="interim-text">{interimText}</span>
            </div>
          {/if}
          <button
            class="control-btn dictation"
            class:listening={dictationListening}
            class:voice-active={dictationListening && voiceLevel > 0.05}
            on:click={toggleDictation}
            title={dictationListening ? $t('tabBar.stopDictation') : $t('tabBar.startDictation')}
            style="--voice-glow: {6 + voiceLevel * 30}px; --voice-alpha: {0.4 + voiceLevel * 0.6}; --voice-scale: {1 + voiceLevel * 0.15};"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill={dictationListening ? 'currentColor' : 'none'} stroke="currentColor" stroke-width="2">
              <path d="M12 1a3 3 0 0 0-3 3v8a3 3 0 0 0 6 0V4a3 3 0 0 0-3-3z"/>
              <path d="M19 10v2a7 7 0 0 1-14 0v-2"/>
              <line x1="12" y1="19" x2="12" y2="23"/>
              <line x1="8" y1="23" x2="16" y2="23"/>
            </svg>
          </button>
        </div>
      {/if}
    </div>
  </div>
{/if}

<NewTabDialog bind:show={showNewTabDialog} sessionId={newTabSessionId} on:close={closeNewTabTarget} />
<QuickTerminalDialog bind:show={showQuickTerminalDialog} sessionId={quickTerminalSessionId} on:close={closeQuickTerminalTarget} />

<TabColorDialog
  bind:show={showTabColorDialog}
  sessionId={tabColorSessionId}
  tab={tabColorTarget}
  on:applied={handleTabColorApplied}
  on:close={closeTabColor}
/>

<ConfirmDialog
  bind:show={showDeleteConfirm}
  title={$t('tabBar.deleteTitle')}
  message={$t('tabBar.deleteMessage', { name: deleteSessionTarget?.name || '' })}
  confirmText={$t('tabBar.deleteConfirm')}
  cancelText={$t('common.cancel')}
  variant="danger"
  on:confirm={confirmDelete}
  on:cancel={cancelSessionDelete}
/>

<ConfirmDialog
  bind:show={showStopRunnerConfirm}
  title={$t('runner.stopConfirmTitle')}
  message={$t('runner.stopConfirmMessage', { command: stopRunnerTarget?.command ?? '' })}
  confirmText={$t('runner.stopConfirm')}
  cancelText={$t('common.cancel')}
  variant="warning"
  on:confirm={confirmStopRunner}
  on:cancel={cancelStopRunner}
/>

<ConfirmDialog
  bind:show={showDeleteTabConfirm}
  title={$t('tabBar.deleteTabTitle')}
  message={$t('tabBar.deleteTabMessage')}
  confirmText={$t('tabBar.deleteConfirm')}
  cancelText={$t('common.cancel')}
  variant="danger"
  on:confirm={confirmDeleteTab}
  on:cancel={cancelTabDelete}
/>

{#if showRunCommandEditor}
  <div class="dialog-overlay" use:autoFocusDialog on:click|self={cancelRunCommand} on:keydown={handleRunCommandKeydown} role="dialog" aria-modal="true" tabindex="-1">
    <div class="dialog-content extra-args-dialog">
      <div class="dialog-header">
        <h2>{$t('runner.editTitle')}</h2>
        <DialogCloseButton on:click={cancelRunCommand} />
      </div>
      <div class="dialog-body">
        <!-- svelte-ignore a11y-autofocus -->
        <input
          class="extra-args-input"
          type="text"
          bind:value={runCommandValue}
          on:keydown={handleRunCommandKeydown}
          placeholder="./gradlew bootRun"
          autofocus
        />
        <span class="extra-args-hint">{$t('runner.editHint')}</span>
      </div>
      <div class="dialog-footer">
        <button class="btn-cancel" on:click={cancelRunCommand}>{$t('common.cancel')}</button>
        <button class="btn-primary" on:click={saveRunCommand}>{$t('common.save')}</button>
      </div>
    </div>
  </div>
{/if}

{#if showExtraArgsEditor}
  <div class="dialog-overlay" use:autoFocusDialog on:click|self={cancelExtraArgs} on:keydown={handleExtraArgsKeydown} role="dialog" aria-modal="true" tabindex="-1">
    <div class="dialog-content extra-args-dialog">
      <div class="dialog-header">
        <h2>{$t('tabBar.extraArgsTitle')}</h2>
        <DialogCloseButton on:click={cancelExtraArgs} />
      </div>
      <div class="dialog-body">
        <input
          class="extra-args-input"
          type="text"
          bind:value={extraArgsValue}
          on:keydown={handleExtraArgsKeydown}
          placeholder="--model opus --verbose"
          autofocus
        />
        <span class="extra-args-hint">{$t('tabBar.extraArgsHint')}</span>
      </div>
      <div class="dialog-footer">
        <button class="btn-cancel" on:click={cancelExtraArgs}>{$t('common.cancel')}</button>
        <button class="btn-primary" on:click={saveExtraArgs}>{$t('tabBar.extraArgsSave')}</button>
      </div>
    </div>
  </div>
{/if}

<TabViewOrderDialog
  bind:show={showViewOrderDialog}
  sessionId={viewOrderTarget.sessionId}
  windowIdx={viewOrderTarget.windowIdx}
  tabName={viewOrderTarget.name}
/>

<MoveTabDialog
  bind:show={showMoveTabDialog}
  mode="tab"
  sourceId={moveTabTarget.sessionId}
  windowIdx={moveTabTarget.windowIdx}
  name={moveTabTarget.name}
  onlyTab={moveTabTarget.onlyTab}
/>

<TabMovePrompts />

<Toast bind:show={showErrorToast} message={errorMessage} revision={errorToastRevision} variant="error" duration={9000} />

<style>
  .tab-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 12px 0;
    background: linear-gradient(180deg, rgba(0, 0, 0, 0.3) 0%, rgba(0, 0, 0, 0.2) 100%);
    border-bottom: 1px solid rgba(255, 255, 255, 0.05);
  }

  .tabs-container {
    display: flex;
    align-items: flex-end;
    gap: 4px;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .tabs-container::-webkit-scrollbar {
    display: none;
  }

  .tab {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 16px;
    background: rgba(255, 255, 255, 0.03);
    border: 1px solid rgba(255, 255, 255, 0.05);
    border-bottom: none;
    border-radius: 10px 10px 0 0;
    font-size: 13px;
    font-weight: 500;
    color: #6b7280;
    cursor: pointer;
    transition: all 0.2s ease;
    white-space: nowrap;
    min-width: 0;
  }

  .tab:hover:not(.active) {
    background: rgba(255, 255, 255, 0.06);
    color: #9ca3af;
  }

  .tab.active {
    background: linear-gradient(180deg, rgba(var(--accent-rgb), 0.15) 0%, rgba(var(--accent-rgb), 0.08) 100%);
    border-color: rgba(var(--accent-rgb), 0.3);
    color: white;
    box-shadow: 0 -4px 20px rgba(var(--accent-rgb), 0.15);
  }

  .tab.tab-dragging {
    opacity: 0.4;
    transform: scale(0.95);
  }

  /* A line in the gap the tab will land in, on the side the cursor is nearest.
     It used to be a left border whichever way the tab came from, so half of
     every drag pointed at the wrong gap. Drawn as an overlay rather than a
     border so it does not move the tabs around while dragging over them. */
  .tab.tab-drop-before,
  .tab.tab-drop-after {
    position: relative;
  }

  .tab.tab-drop-before::after,
  .tab.tab-drop-after::after {
    content: '';
    position: absolute;
    top: 2px;
    bottom: 2px;
    width: 3px;
    background: var(--accent-light);
    border-radius: 2px;
    /* Enough to read at a glance against the tab beside it. */
    box-shadow: 0 0 6px rgba(var(--accent-rgb), 0.8);
    pointer-events: none;
  }

  .tab.tab-drop-before::after {
    left: -2px;
  }

  .tab.tab-drop-after::after {
    right: -2px;
  }

  .tab.tab-dropped {
    animation: tab-drop-flash 0.5s ease-out;
  }

  /* While the move is in flight.
     The reorder waits on the backend and on the reload that follows it, so
     the bar does not change at the moment the mouse is released — the drop
     reads as ignored. This says the tab is on its way.
     A pulse rather than a spinner: a spinner in a tab would compete with the
     agent's own status dot, which means something else entirely. */
  .tab.tab-moving {
    /* The delay matters: a move usually lands in well under a second, and
       without it the pulse would flash once on every successful drop. It only
       becomes visible when the wait is long enough to be worth explaining. */
    animation: tab-moving-pulse 0.9s ease-in-out 0.15s infinite;
  }

  @keyframes tab-moving-pulse {
    0%, 100% {
      background: rgba(var(--accent-rgb), 0.10);
    }
    50% {
      background: rgba(var(--accent-rgb), 0.28);
    }
  }

  /* Nothing moves for someone who asked not to be moved. The pulse is a
     colour change, which is safe; the delay above is what keeps it quiet. */
  @media (prefers-reduced-motion: reduce) {
    .tab.tab-moving {
      animation: none;
      background: rgba(var(--accent-rgb), 0.18);
    }
  }

  @keyframes tab-drop-flash {
    0% {
      background: rgba(var(--accent-rgb), 0.4);
      box-shadow: 0 0 12px rgba(var(--accent-rgb), 0.6);
    }
    100% {
      background: rgba(255, 255, 255, 0.03);
      box-shadow: none;
    }
  }

  .tab.dead,
  .tab.stopped {
    opacity: 0.6;
    filter: grayscale(1);
    color: #6b7280;
  }

  .tab.dead.active,
  .tab.stopped.active {
    opacity: 0.8;
    filter: grayscale(1);
    background: linear-gradient(180deg, rgba(107, 114, 128, 0.15) 0%, rgba(107, 114, 128, 0.08) 100%);
    border-color: rgba(107, 114, 128, 0.3);
    box-shadow: none;
    color: #9ca3af;
  }

  .tab.dead .tab-indicator,
  .tab.stopped .tab-indicator {
    opacity: 0.3;
  }

  .tab-indicator {
    position: absolute;
    top: 0;
    left: 50%;
    transform: translateX(-50%);
    width: 30px;
    height: 3px;
    border-radius: 0 0 3px 3px;
    opacity: 0;
    transition: opacity 0.2s ease;
  }

  /* Inline per-tab activity dot (busy/waiting), shown before the agent icon. */
  .tab-run-btn {
    display: inline-flex; align-items: center; justify-content: center;
    width: 16px; height: 16px; flex-shrink: 0; cursor: pointer;
    border-radius: 3px; font-size: 9px; line-height: 1;
    color: #a1a1aa; background: rgba(255, 255, 255, 0.07);
  }
  .tab-run-btn:hover { color: #e4e4e7; background: rgba(255, 255, 255, 0.14); }
  .tab-run-btn.running { color: #fb7185; background: rgba(251, 113, 133, 0.14); }
  .tab-run-btn.running:hover { background: rgba(251, 113, 133, 0.24); }
  .tab-run-btn.failed { color: #fbbf24; background: rgba(251, 191, 36, 0.14); }
  .runner-spin { display: inline-block; animation: runner-spin 900ms linear infinite; }
  @keyframes runner-spin { to { transform: rotate(360deg); } }

  .tab-status-dot {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
    margin-right: 1px;
  }

  .tab.active .tab-indicator {
    opacity: 1;
  }

  .tab-name {
    max-width: 120px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .tab-rename-input {
    max-width: 120px;
    font-size: 13px;
    font-weight: 500;
    color: #e4e4e7;
    background: rgba(var(--accent-rgb), 0.15);
    border: 1px solid rgba(var(--accent-rgb), 0.4);
    border-radius: 4px;
    padding: 1px 4px;
    outline: none;
    min-width: 60px;
  }

  .tab-rename-input:focus {
    border-color: rgba(var(--accent-rgb), 0.7);
    box-shadow: 0 0 0 2px rgba(var(--accent-rgb), 0.2);
  }

  /* The marker for a tab that runs on a server. Sized and coloured like the
     other tab badges so the bar keeps one visual language. */
  /* Agent update waiting: colours as in the session list. */
  /* A filled disc rather than a bare glyph: a 10px arrow in a tab title was
     easy to miss, and missing it is the whole problem it is there for. */
  .tab-update-badge {
    --update-rgb: 96, 165, 250;
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    font-size: 12px;
    font-weight: 700;
    line-height: 1;
    color: rgb(var(--update-rgb));
    background: rgba(var(--update-rgb), 0.2);
    box-shadow: inset 0 0 0 1px rgba(var(--update-rgb), 0.55);
  }

  .tab-update-badge.blocking {
    --update-rgb: 251, 191, 36;
    /* The agent is waiting on an answer about the update. */
    animation: tab-update-pulse 1.6s ease-in-out infinite;
  }

  .tab-update-badge.restart {
    --update-rgb: 74, 222, 128;
  }

  @keyframes tab-update-pulse {
    50% { box-shadow: inset 0 0 0 1px rgba(var(--update-rgb), 0.55), 0 0 0 3px rgba(var(--update-rgb), 0.25); }
  }

  @media (prefers-reduced-motion: reduce) {
    .tab-update-badge.blocking { animation: none; }
  }

  .tab-remote-badge {
    display: flex;
    align-items: center;
    flex: none;
    color: #7dd3fc;
    opacity: 0.85;
  }

  .tab-duplicate-badge {
    color: #fbbf24;
    font-size: 11px;
    flex-shrink: 0;
  }

  .tab-nostatus-badge {
    display: inline-flex;
    align-items: center;
    color: #71717a;
    opacity: 0.8;
    flex-shrink: 0;
  }

  .tab-theme-wrap { position: relative; }
  .tab-theme-list {
    max-height: 300px; overflow-y: auto; margin: 4px 0 4px 10px; padding: 6px 8px 6px 6px;
    width: 340px; border-left: 2px solid rgba(var(--accent-rgb), .3);
  }

  .tab-context-menu {
    position: fixed;
    z-index: 1000;
    min-width: 140px;
    background: var(--bg-raised);
    border: 1px solid rgba(var(--accent-rgb), 0.3);
    border-radius: 8px;
    box-shadow: 0 8px 32px rgba(0, 0, 0, 0.5);
    padding: 4px;
  }

  /* Shown but inert when the tab has no size of its own — there is nothing
     to reset, and hiding it made the entry hard to find when it mattered. */
  .tab-context-menu-item.disabled {
    opacity: 0.4;
    cursor: default;
  }
  .tab-context-menu-item.disabled:hover {
    background: none;
  }

  .tab-context-menu-item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 8px 12px;
    font-size: 13px;
    color: #e4e4e7;
    background: none;
    border: none;
    border-radius: 6px;
    cursor: pointer;
    transition: all 0.15s ease;
    text-align: left;
  }

  .tab-context-menu-item:hover {
    background: rgba(var(--accent-rgb), 0.15);
  }

  .tab-context-menu-item.delete {
    color: #f87171;
  }

  .tab-context-menu-item.delete:hover {
    background: rgba(239, 68, 68, 0.15);
  }

  .tab-dead {
    display: flex;
    align-items: center;
    color: #f87171;
  }

  .tab-extra-args-badge {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    border-radius: 4px;
    background: rgba(var(--accent-rgb), 0.2);
    color: var(--accent-light);
    flex-shrink: 0;
  }

  .tab-separator {
    width: 1px;
    height: 24px;
    background: rgba(255, 255, 255, 0.1);
    margin: 0 8px;
    align-self: center;
    flex-shrink: 0;
  }

  .tab-spacer {
    flex: 1;
  }

  .diff-tab {
    flex-shrink: 0;
    margin-bottom: 0;
  }

  .diff-tab.active {
    background: linear-gradient(180deg, rgba(96, 165, 250, 0.15) 0%, rgba(96, 165, 250, 0.08) 100%);
    border-color: rgba(96, 165, 250, 0.3);
    color: #60a5fa;
    box-shadow: 0 -4px 20px rgba(96, 165, 250, 0.15);
  }

  .diff-tab svg {
    color: #60a5fa;
  }

  .session-controls {
    display: flex;
    align-items: center;
    gap: 4px;
    margin-bottom: 8px;
    flex-shrink: 0;
  }

  .control-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    background: rgba(255, 255, 255, 0.03);
    border: 1px solid rgba(255, 255, 255, 0.08);
    border-radius: 8px;
    color: #6b7280;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .control-btn:hover {
    background: rgba(255, 255, 255, 0.08);
    border-color: rgba(255, 255, 255, 0.15);
    color: #9ca3af;
  }

  .control-btn.add-tab:hover {
    background: rgba(var(--accent-rgb), 0.15);
    border-color: rgba(var(--accent-rgb), 0.3);
    color: var(--accent-light);
  }

  .control-btn.start {
    color: #4ade80;
  }

  .control-btn.start:hover {
    background: rgba(34, 197, 94, 0.15);
    border-color: rgba(34, 197, 94, 0.3);
    color: #4ade80;
  }

  .control-btn.resume {
    color: #60a5fa;
  }

  .control-btn.resume:hover {
    background: rgba(59, 130, 246, 0.15);
    border-color: rgba(59, 130, 246, 0.3);
    color: #60a5fa;
  }

  .control-btn.refresh {
    color: #34d399;
  }

  .control-btn.refresh:hover {
    background: rgba(16, 185, 129, 0.15);
    border-color: rgba(16, 185, 129, 0.3);
    color: #34d399;
  }

  .control-btn.stop {
    color: #f87171;
  }

  .control-btn.stop:hover {
    background: rgba(239, 68, 68, 0.15);
    border-color: rgba(239, 68, 68, 0.3);
    color: #f87171;
  }

  .control-btn.delete:hover {
    background: rgba(239, 68, 68, 0.15);
    border-color: rgba(239, 68, 68, 0.3);
    color: #f87171;
  }

  .control-btn.favorite {
    color: #6b7280;
  }

  .control-btn.favorite:hover {
    background: rgba(251, 191, 36, 0.15);
    border-color: rgba(251, 191, 36, 0.3);
    color: #fbbf24;
  }

  .control-btn.favorite.active {
    color: #fbbf24;
    text-shadow: 0 0 8px rgba(251, 191, 36, 0.6);
  }

  .control-btn.favorite.active:hover {
    background: rgba(251, 191, 36, 0.2);
    border-color: rgba(251, 191, 36, 0.4);
  }

  .control-btn.color:hover {
    background: rgba(var(--accent-rgb), 0.15);
    border-color: rgba(var(--accent-rgb), 0.3);
    color: var(--accent-light);
  }

  .control-divider {
    width: 1px;
    height: 20px;
    background: rgba(255, 255, 255, 0.1);
    margin: 0 4px;
  }

  .control-btn.dictation {
    color: #6b7280;
    transition: all 0.15s ease-out;
  }

  .control-btn.dictation:hover {
    background: rgba(239, 68, 68, 0.15);
    border-color: rgba(239, 68, 68, 0.3);
    color: #f87171;
  }

  .control-btn.dictation.listening {
    color: #ef4444;
    background: rgba(239, 68, 68, 0.2);
    border-color: rgba(239, 68, 68, 0.4);
  }

  .control-btn.dictation.voice-active {
    box-shadow: 0 0 var(--voice-glow, 6px) rgba(239, 68, 68, var(--voice-alpha, 0.4));
    transform: scale(var(--voice-scale, 1));
  }

  .dictation-wrapper {
    position: relative;
    overflow: visible;
  }

  .session-controls {
    overflow: visible;
  }

  .interim-overlay {
    position: absolute;
    bottom: calc(100% + 8px);
    right: 0;
    background: rgba(30, 30, 40, 0.95);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 8px;
    padding: 6px 12px;
    white-space: nowrap;
    max-width: 300px;
    overflow: hidden;
    text-overflow: ellipsis;
    z-index: 100;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.4);
    animation: interim-fade-in 0.15s ease-out;
    pointer-events: none;
  }

  .interim-text {
    font-size: 13px;
    color: rgba(239, 68, 68, 0.9);
    font-style: italic;
  }

  @keyframes interim-fade-in {
    from {
      opacity: 0;
      transform: translateY(4px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }

  .dictation-buffer {
    position: fixed;
    top: 80px;
    right: 12px;
    background: rgba(25, 25, 35, 0.98);
    border: 1px solid rgba(239, 68, 68, 0.3);
    border-radius: 12px;
    padding: 12px;
    width: 600px;
    height: 320px;
    min-width: 300px;
    min-height: 150px;
    z-index: 9999;
    box-shadow: 0 12px 48px rgba(0, 0, 0, 0.6), 0 0 0 1px rgba(239, 68, 68, 0.1);
    animation: interim-fade-in 0.15s ease-out;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .dictation-buffer.live-preview {
    height: 120px;
    min-height: 80px;
  }

  .dictation-buffer.live-preview .buffer-editor {
    cursor: default;
    user-select: none;
    opacity: 0.9;
  }

  .buffer-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    cursor: grab;
    user-select: none;
  }

  .dictation-buffer.dragging .buffer-header {
    cursor: grabbing;
  }

  .dictation-buffer.dragging,
  .dictation-buffer.resizing {
    user-select: none;
  }

  .buffer-title {
    font-size: 13px;
    font-weight: 600;
    color: #f87171;
    letter-spacing: 0.02em;
  }

  .buffer-close {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    background: rgba(255, 255, 255, 0.05);
    border: 1px solid rgba(255, 255, 255, 0.1);
    border-radius: 6px;
    color: #6b7280;
    cursor: pointer;
    transition: all 0.15s ease;
    padding: 0;
  }

  .buffer-close:hover {
    background: rgba(239, 68, 68, 0.15);
    border-color: rgba(239, 68, 68, 0.3);
    color: #f87171;
  }

  .buffer-editor {
    width: 100%;
    flex: 1;
    min-height: 60px;
    overflow-y: auto;
    background: rgba(255, 255, 255, 0.05);
    border: 1px solid rgba(255, 255, 255, 0.1);
    border-radius: 8px;
    color: #e5e7eb;
    font-size: 14px;
    line-height: 1.5;
    font-family: inherit;
    padding: 10px;
    outline: none;
    transition: border-color 0.2s;
    white-space: pre-wrap;
    word-break: break-word;
  }

  .buffer-editor:focus {
    border-color: rgba(239, 68, 68, 0.4);
  }

  .buffer-editor :global(.interim-span) {
    color: #b0b8c4;
    font-style: italic;
  }

  .buffer-actions {
    display: flex;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
  }

  .buffer-left-actions {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .buffer-toggles {
    display: flex;
    flex-direction: row;
    gap: 12px;
  }

  .buffer-hint {
    font-size: 12px;
    color: #4b5563;
  }

  .buffer-setting-toggle {
    display: flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    user-select: none;
    background: none;
    border: none;
    padding: 0;
  }

  .mini-toggle-track {
    display: block;
    width: 28px;
    height: 14px;
    background: rgba(255, 255, 255, 0.1);
    border-radius: 7px;
    position: relative;
    transition: background 0.2s ease;
    flex-shrink: 0;
  }

  .buffer-setting-toggle.active .mini-toggle-track {
    background: rgba(239, 68, 68, 0.5);
  }

  .mini-toggle-thumb {
    position: absolute;
    top: 2px;
    left: 2px;
    width: 10px;
    height: 10px;
    background: #4b5563;
    border-radius: 50%;
    transition: all 0.2s ease;
  }

  .buffer-setting-toggle.active .mini-toggle-thumb {
    left: 16px;
    background: #f87171;
  }

  .buffer-toggle-label {
    font-size: 12px;
    color: #6b7280;
  }

  .buffer-btn {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 6px 14px;
    border-radius: 6px;
    font-size: 13px;
    font-weight: 500;
    cursor: pointer;
    transition: all 0.15s ease;
    border: 1px solid transparent;
  }

  .buffer-btn.send {
    background: rgba(239, 68, 68, 0.2);
    border-color: rgba(239, 68, 68, 0.3);
    color: #f87171;
  }

  .buffer-btn.send:hover {
    background: rgba(239, 68, 68, 0.3);
    border-color: rgba(239, 68, 68, 0.5);
  }

  .buffer-btn.send:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }

  .buffer-btn-group {
    display: flex;
    gap: 6px;
  }

  .buffer-btn.trash {
    background: rgba(255, 255, 255, 0.05);
    border-color: rgba(255, 255, 255, 0.1);
    color: #6b7280;
  }

  .buffer-btn.trash:hover {
    background: rgba(239, 68, 68, 0.15);
    border-color: rgba(239, 68, 68, 0.3);
    color: #f87171;
  }


  /* Extra Args Editor */
  /* The shared dialog chrome (style.css); only the width is its own. */
  .extra-args-dialog {
    max-width: min(400px, 90vw);
  }

  .extra-args-input {
    width: 100%;
    padding: 10px 14px;
    background: rgba(0, 0, 0, 0.3);
    border: 1px solid rgba(255, 255, 255, 0.1);
    border-radius: 8px;
    font-size: 14px;
    font-family: 'JetBrains Mono', monospace;
    color: #e4e4e7;
    outline: none;
    transition: border-color 0.2s ease;
  }

  .extra-args-input:focus {
    border-color: rgba(var(--accent-rgb), 0.5);
    box-shadow: 0 0 0 3px rgba(var(--accent-rgb), 0.1);
  }

  .extra-args-input::placeholder {
    color: #4b5563;
  }

  .extra-args-hint {
    display: block;
    font-size: 12px;
    color: #6b7280;
    margin-top: 8px;
  }

  /* Resize edges */
  .resize-edge, .resize-corner { position: absolute; z-index: 1; }
  .resize-edge.n { top: -3px; left: 6px; right: 6px; height: 6px; cursor: ns-resize; }
  .resize-edge.s { bottom: -3px; left: 6px; right: 6px; height: 6px; cursor: ns-resize; }
  .resize-edge.e { right: -3px; top: 6px; bottom: 6px; width: 6px; cursor: ew-resize; }
  .resize-edge.w { left: -3px; top: 6px; bottom: 6px; width: 6px; cursor: ew-resize; }
  .resize-corner.nw { top: -3px; left: -3px; width: 10px; height: 10px; cursor: nwse-resize; }
  .resize-corner.ne { top: -3px; right: -3px; width: 10px; height: 10px; cursor: nesw-resize; }
  .resize-corner.sw { bottom: -3px; left: -3px; width: 10px; height: 10px; cursor: nesw-resize; }
  .resize-corner.se { bottom: -3px; right: -3px; width: 10px; height: 10px; cursor: nwse-resize; }
</style>
