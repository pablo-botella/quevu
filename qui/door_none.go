//go:build !cgo || !(windows || linux || darwin) || (linux && quevu_nogui)

package qui

import "unsafe"

// The door of a program with no window: built for a system the window
// does not exist for, without cgo, or for Linux with the quevu_nogui
// tag.
// Nothing is shown and nothing happens; Run says so at once.

func uiAvailable() bool { return false }
func uiHasTray() bool   { return false }

func uiHasGuests() bool { return false }

// uiHostAdd says there is no place to lend, and uiCall nowhere to run.
func uiHostAdd(string, int32, unsafe.Pointer) uint32       { return 0 }
func uiCall(uint32, unsafe.Pointer, unsafe.Pointer) uint32 { return 0 }
func uiDropGuests()                                        {}

// uiRun returns the code of a system with no visual part.
func uiRun(string) int32 { return -1 }

func uiQuit()                                             {}
func uiText(uint32, string)                               {}
func uiConsoleAdd(string, int32) uint32                   { return 0 }
func uiControlsAdd(string, int32) uint32                  { return 0 }
func uiTabTitle(uint32, string)                           {}
func uiTabClosable(uint32)                                {}
func uiTabSelect(uint32)                                  {}
func uiTabRemove(uint32)                                  {}
func uiTabNote(uint32, string)                            {}
func uiTabVerbs(uint32, []uiVerb)                         {}
func uiControlAdd(uint32, string) uint32                  { return 0 }
func uiControlState(_, _, _ uint32, _ string, _ []uiVerb) {}
func uiControlRemove(uint32)                              {}
func uiConsoleDeliver(_, _, _ uint32, _ []uiChunk)        {}
func uiConsoleTime(_, _ uint32)                           {}
func uiMenuAdd(uint32, string, uint32) uint32             { return 0 }
func uiMenuSet(uint32, string, uint32)                    {}
func uiMenuRemove(uint32)                                 {}
func uiSetting(_, _ uint32)                               {}
func uiIcon([]byte)                                       {}
func uiShow(uint32)                                       {}
func uiFindText(uint32) string                            { return "" }
func uiFindRange(uint32) (int64, int64)                   { return 0, 0 }
func uiConsoleGoto(uint32, []uiChunk, uint64, uint32)     {}
func uiFindStatus(uint32, string, uint64, uint32)         {}

// uiNextEvent says the window is gone: there never was one.
func uiNextEvent(int32) (uiEvent, int32) { return uiEvent{}, -1 }
