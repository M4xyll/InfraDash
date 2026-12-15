// Package tui is the premium, animated installer experience built with
// Bubble Tea v2, Lip Gloss v2, Bubbles v2 and Harmonica springs.
//
// Screens: splash → welcome → system checks → configure → review →
// install → done (success or failure). All installation work is performed
// by the UI-agnostic engine (package steps) in a goroutine whose events
// reach the model as tea messages.
//
// Motion rules: a single frame clock ticks only while something is
// actually animating (springs not at rest, splash, staggered checks,
// particles), spinners tick only while visible, and --no-animations snaps
// every animation to its final state, so an idle installer uses no CPU.
package tui
