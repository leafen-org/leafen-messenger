package messenger

import "time"

// What the messenger does on its own time waits while the server holds its
// work (account.Checks.WorkHeld): its data moved to another server, it follows
// one as its standby, or its standby may have taken over. That server says the
// reminders, sends what was scheduled, starts the workflows, tells the apps and
// the other servers and keeps the lines of its bridges, from the same data: done here
// too, everything reached people twice (2026-12-30). Each loop asks as it
// begins a turn, and one that asks again after each thing it did asks then; it
// goes on from where it was once the server may again. What someone here asked
// for goes on: a server that takes no changes lets nobody ask.

// heldLook is how often held work looks whether it may go on.
var heldLook = 2 * time.Second

// held says whether the server holds its work now.
func (w *web) held() bool { return w.checks.WorkHeld != nil && w.checks.WorkHeld() }

// unheld waits while it does; it is false once there is to be no more work, as
// the messenger's file closes.
func (w *web) unheld() bool {
	for w.held() {
		select {
		case <-w.loops.over():
			return false
		case <-time.After(heldLook):
		}
	}
	return true
}
