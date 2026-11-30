package player

type audioOutput struct {
	id      uint32
	private bool
	alive   bool
	jack    bool
	source  uint32
}

func outputDisconnected(previous, current audioOutput) bool {
	return previous.id != 0 && previous.private &&
		(previous.id != current.id || !current.alive || previous.jack && !current.jack || previous.source != current.source)
}

func (p *MPV) pauseForOutputLoss() error {
	if err := p.Command("set_property", "pause", true); err != nil {
		return err
	}
	return p.Command("script-message", "fnmusic-output-disconnected")
}
