// Package maa binds MaaCore through its C ABI using purego. The native
// library and resources are supplied by the caller; production builds work
// with CGO_ENABLED=0.
//
// # Lifecycle
//
// One process may hold one Core at a time, created by Open. Open may be
// retried after a failed load or initialization once the loaded library
// has been unloaded; a failed cleanup or a failed Unload makes the process
// permanently unavailable (ErrUnavailable). A Core holds one Session at a
// time. Session Close destroys the native instance but
// does not close the Core, so a later NewSession may follow on the same Core.
// Core Unload releases the native library after the Session is closed; after a
// successful Unload the process may Open another Core. A failed Unload leaves
// the Core open and reusable. Open loads Config.ResourceRoot; Core.LoadResource
// loads an additional resource root, such as platform_diff/iOS, into the same
// open Core.
//
// Session.Close is idempotent and never calls Stop. Fault is closed on the
// first binding fault, before cleanup. Done is closed only after Destroy
// returned, callbacks drained, pending Operations settled and Events closed.
// Err is frozen in the same critical section that closes Done.
//
// Core.Close closes the active Session and unloads the library; while it is in
// progress the Core rejects new Sessions and resource loads. Core.Done is
// closed after Unload or Close finished all cleanup. A caller that observes a
// Close timeout must treat the process as unavailable rather than opening
// another Core.
//
// # Events
//
// Events returns one channel with a single consumer. The callback is its only
// sender and Close its only closer; buffered events stay readable after Close.
// The queue is fail-stop: a full queue or a single event above MaxEventBytes
// faults the session. Sequence numbers delivery attempts, so gaps explain
// dropped events; LostEvents counts every binding-side drop.
//
// # Asynchronous calls
//
// Connect, Click, Screencap and AttachWindow return an Operation. A non-zero
// ID only proves that the submission was accepted. Operation.Wait associates
// the completion by async_call_id; what is diagnostic only. Wait may be
// repeated and called concurrently, and cancelling its context ends only that
// wait. Connect requires an absolute ADBPath unless the Session was created
// with TouchMode MacPlayTools or PlayTools, which ignores the ADB path and
// accepts an empty value.
//
// # Errors
//
// Sentinel errors distinguish one recovery action each. Read paths return the
// non-fatal ErrOutputInvalid; ErrProtocol is fatal and implies Fault is
// already closed. LoadError and FaultError preserve the cause with %w.
//
// # Deployment
//
// Linux and macOS load the library with dlopen/dlsym. Windows uses
// LoadLibraryExW and preloads MaaWin32ControlUnit.dll and MaaAdbControlUnit.dll
// from the library directory when present; it never changes process-wide DLL
// search paths. On Linux amd64 and arm64 the binding saves the host signal
// handlers before loading MaaCore and restores them after a successful Unload;
// other platforms rely on the caller to keep the process alive or restart
// after unload.
package maa
