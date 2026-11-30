package player

import (
	"fmt"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	audioSystem  = 1
	audioGlobal  = 0x676c6f62
	audioOut     = 0x6f757470
	audioDefault = 0x644f7574
	audioJack    = 0x6a61636b
	audioSource  = 0x73737263
	audioAlive   = 0x6c69766e
)

type audioProperty struct {
	selector uint32
	scope    uint32
	element  uint32
}

type audioListener struct {
	object   uint32
	property audioProperty
}

type coreAudio struct {
	get       func(uint32, *audioProperty, uint32, uintptr, *uint32, unsafe.Pointer) int32
	add       func(uint32, *audioProperty, uintptr, uintptr) int32
	remove    func(uint32, *audioProperty, uintptr, uintptr) int32
	getString func(uintptr, *byte, int64, uint32) bool
	release   func(uintptr)
}

func openCoreAudio() (coreAudio, error) {
	var api coreAudio
	library, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return api, err
	}
	foundation, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return api, err
	}
	purego.RegisterLibFunc(&api.get, library, "AudioObjectGetPropertyData")
	purego.RegisterLibFunc(&api.add, library, "AudioObjectAddPropertyListener")
	purego.RegisterLibFunc(&api.remove, library, "AudioObjectRemovePropertyListener")
	purego.RegisterLibFunc(&api.getString, foundation, "CFStringGetCString")
	purego.RegisterLibFunc(&api.release, foundation, "CFRelease")
	return api, nil
}

func (api coreAudio) number(object uint32, property audioProperty) (uint32, bool) {
	var value uint32
	size := uint32(4)
	status := api.get(object, &property, 0, 0, &size, unsafe.Pointer(&value))
	return value, status == 0
}

func (api coreAudio) output() (audioOutput, error) {
	id, ok := api.number(audioSystem, audioProperty{selector: audioDefault, scope: audioGlobal})
	if !ok {
		return audioOutput{}, fmt.Errorf("无法读取系统默认音频输出")
	}
	if id == 0 {
		return audioOutput{}, nil
	}
	alive, _ := api.number(id, audioProperty{selector: audioAlive, scope: audioGlobal})
	transport, _ := api.number(id, audioProperty{selector: 0x7472616e, scope: audioGlobal})
	jack, _ := api.number(id, audioProperty{selector: audioJack, scope: audioOut})
	if jack == 0 {
		jack, _ = api.number(id, audioProperty{selector: audioJack, scope: audioGlobal})
	}
	source, _ := api.number(id, audioProperty{selector: audioSource, scope: audioOut})
	var uid uintptr
	size := uint32(unsafe.Sizeof(uid))
	property := audioProperty{selector: 0x75696420, scope: audioGlobal}
	name := ""
	if api.get(id, &property, 0, 0, &size, unsafe.Pointer(&uid)) == 0 && uid != 0 {
		var buffer [1024]byte
		if api.getString(uid, &buffer[0], int64(len(buffer)), 0x08000100) {
			name = strings.ToLower(strings.TrimRight(string(buffer[:]), "\x00"))
		}
		api.release(uid)
	}
	private := jack != 0 || strings.Contains(name, "headphone") ||
		transport == 0x75736220 || transport == 0x626c7565 || transport == 0x626c6561
	return audioOutput{id: id, private: private, alive: alive != 0, jack: jack != 0, source: source}, nil
}

func (api coreAudio) watchDevice(id uint32, callback uintptr) []audioListener {
	var listeners []audioListener
	for _, property := range []audioProperty{
		{selector: audioAlive, scope: audioGlobal},
		{selector: audioJack, scope: audioOut},
		{selector: audioJack, scope: audioGlobal},
		{selector: audioSource, scope: audioOut},
	} {
		if _, ok := api.number(id, property); !ok {
			continue
		}
		if api.add(id, &property, callback, 0) == 0 {
			listeners = append(listeners, audioListener{id, property})
		}
	}
	return listeners
}

func (api coreAudio) removeListeners(listeners []audioListener, callback uintptr) {
	for _, listener := range listeners {
		api.remove(listener.object, &listener.property, callback, 0)
	}
}

func (p *MPV) watchAudioOutput() error {
	api, err := openCoreAudio()
	if err != nil {
		return err
	}
	previous, err := api.output()
	if err != nil {
		return err
	}
	changed := make(chan struct{}, 1)
	callback := purego.NewCallback(func(object, count uint32, addresses, context uintptr) int32 {
		select {
		case changed <- struct{}{}:
		default:
		}
		return 0
	})
	property := audioProperty{selector: audioDefault, scope: audioGlobal}
	if status := api.add(audioSystem, &property, callback, 0); status != 0 {
		return fmt.Errorf("监听系统音频输出失败: %d", status)
	}
	listeners := api.watchDevice(previous.id, callback)
	stop, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		defer api.remove(audioSystem, &property, callback, 0)
		defer func() { api.removeListeners(listeners, callback) }()
		for {
			select {
			case <-stop:
				return
			case <-changed:
				current, err := api.output()
				if err != nil {
					continue
				}
				if outputDisconnected(previous, current) {
					_ = p.pauseForOutputLoss()
				}
				if previous.id != current.id {
					api.removeListeners(listeners, callback)
					listeners = api.watchDevice(current.id, callback)
				}
				previous = current
			}
		}
	}()
	p.closeAudioWatch = func() {
		close(stop)
		<-finished
	}
	return nil
}
