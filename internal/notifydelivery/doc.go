// Package notifydelivery delivers a run's notifications: it decides which
// settings apply to a run (the snapshot it started with, not the current
// file), batches a coordinator's events, records them for the Web inbox,
// sends the Webhook, and runs the notification command. Every caller bounds
// delivery with a context; a delivery failure is a warning and never changes
// a run's result.
package notifydelivery
