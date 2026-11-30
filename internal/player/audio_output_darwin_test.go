package player

import "testing"

func TestCoreAudioDefaultOutput(t *testing.T) {
	api, err := openCoreAudio()
	if err != nil {
		t.Fatal(err)
	}
	output, err := api.output()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("CoreAudio default output: id=%d alive=%v private=%v jack=%v", output.id, output.alive, output.private, output.jack)
}
