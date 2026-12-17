//go:build !(android && cgo)

package qandroid

func keepRunning(Notice) error { return ErrNotAndroid }
func release()                 {}
