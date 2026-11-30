//go:build !darwin

package player

func (p *MPV) watchAudioOutput() error { return nil }
