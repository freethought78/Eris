//go:build windows

// Windows: the game's sound is everything the PC plays except Eris and the
// programs it started (the call's voices), with Windows' own process
// loopback capture (Windows 10 2004 and later, Windows 11): no driver,
// nothing moved, the host hears everything as usual. Chromium's way of
// leaving its own sound out didn't work on a tester's PC, so the voices came
// back to the people talking (Dev Notes #71).
package gameaudio

/*
#cgo LDFLAGS: -lole32 -luuid
#define COBJMACROS
#define CINTERFACE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <windows.h>
#include <initguid.h>
#include <objbase.h>
#include <mmdeviceapi.h>
#include <audioclient.h>

#ifndef AUDCLNT_STREAMFLAGS_LOOPBACK
#define AUDCLNT_STREAMFLAGS_LOOPBACK 0x00020000
#endif
#ifndef AUDCLNT_STREAMFLAGS_EVENTCALLBACK
#define AUDCLNT_STREAMFLAGS_EVENTCALLBACK 0x00040000
#endif
#define ERIS_AUTOCONVERTPCM 0x80000000
#define ERIS_SRC_DEFAULT_QUALITY 0x08000000

// AUDIOCLIENT_ACTIVATION_PARAMS for process loopback (not in these headers).
typedef struct { DWORD TargetProcessId; DWORD ProcessLoopbackMode; } eris_plb;
typedef struct { DWORD ActivationType; eris_plb plb; } eris_act;

DEFINE_GUID(ERIS_IID_IAgileObject, 0x94ea2b94, 0xe9cc, 0x49e0, 0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90);
DEFINE_GUID(ERIS_IID_Completion, 0x41d949ab, 0x9862, 0x444a, 0x80, 0xf6, 0xc2, 0x61, 0x33, 0x4d, 0xa5, 0xeb);
DEFINE_GUID(ERIS_IID_IAudioClient, 0x1cb9ad4c, 0xdbfa, 0x4c32, 0xb1, 0x78, 0xc2, 0xf5, 0x68, 0xa7, 0x03, 0xb2);
DEFINE_GUID(ERIS_IID_IAudioCaptureClient, 0xc8adbd64, 0xe71e, 0x48a0, 0xa4, 0xde, 0x18, 0x5c, 0x39, 0x5c, 0xd3, 0x17);

typedef HRESULT (WINAPI *eris_activate_fn)(LPCWSTR, REFIID, PROPVARIANT *,
	IActivateAudioInterfaceCompletionHandler *, IActivateAudioInterfaceAsyncOperation **);

// The completion handler: an agile COM object that only signals an event.
typedef struct {
	IActivateAudioInterfaceCompletionHandlerVtbl *lpVtbl;
	LONG refs;
	HANDLE done;
} eris_handler;

static HRESULT STDMETHODCALLTYPE h_qi(IActivateAudioInterfaceCompletionHandler *This, REFIID riid, void **pp) {
	if (IsEqualIID(riid, &IID_IUnknown) || IsEqualIID(riid, &ERIS_IID_Completion) || IsEqualIID(riid, &ERIS_IID_IAgileObject)) {
		*pp = This;
		This->lpVtbl->AddRef(This);
		return S_OK;
	}
	*pp = NULL;
	return E_NOINTERFACE;
}
static ULONG STDMETHODCALLTYPE h_addref(IActivateAudioInterfaceCompletionHandler *This) {
	return InterlockedIncrement(&((eris_handler *)This)->refs);
}
static ULONG STDMETHODCALLTYPE h_release(IActivateAudioInterfaceCompletionHandler *This) {
	eris_handler *h = (eris_handler *)This;
	LONG r = InterlockedDecrement(&h->refs);
	if (r == 0) {
		CloseHandle(h->done);
		free(h);
	}
	return r;
}
static HRESULT STDMETHODCALLTYPE h_completed(IActivateAudioInterfaceCompletionHandler *This, IActivateAudioInterfaceAsyncOperation *op) {
	SetEvent(((eris_handler *)This)->done);
	return S_OK;
}
static IActivateAudioInterfaceCompletionHandlerVtbl h_vtbl = {h_qi, h_addref, h_release, h_completed};

typedef struct {
	IAudioClient *client;
	IAudioCaptureClient *cap;
	HANDLE ev;
	char err[160];
} eris_wcap;

static void eris_wcap_close(eris_wcap *w) {
	if (w->client) { IAudioClient_Stop(w->client); }
	if (w->cap) { IAudioCaptureClient_Release(w->cap); w->cap = NULL; }
	if (w->client) { IAudioClient_Release(w->client); w->client = NULL; }
	if (w->ev) { CloseHandle(w->ev); w->ev = NULL; }
}

// Opens a capture of everything but process pid and its children:
// 48 kHz, stereo, 16-bit. 0, or -1 with w->err set.
static int eris_wcap_open(eris_wcap *w, DWORD pid) {
	CoInitializeEx(NULL, COINIT_MULTITHREADED);
	HMODULE m = LoadLibraryW(L"Mmdevapi.dll");
	eris_activate_fn act = m ? (eris_activate_fn)GetProcAddress(m, "ActivateAudioInterfaceAsync") : NULL;
	if (!act) {
		snprintf(w->err, sizeof w->err, "this Windows can't capture sound by program");
		return -1;
	}
	eris_act p;
	memset(&p, 0, sizeof p);
	p.ActivationType = 1;          // AUDIOCLIENT_ACTIVATION_TYPE_PROCESS_LOOPBACK
	p.plb.TargetProcessId = pid;
	p.plb.ProcessLoopbackMode = 1; // PROCESS_LOOPBACK_MODE_EXCLUDE_TARGET_PROCESS_TREE
	PROPVARIANT pv;
	memset(&pv, 0, sizeof pv);
	pv.vt = VT_BLOB;
	pv.blob.cbSize = sizeof p;
	pv.blob.pBlobData = (BYTE *)&p;
	eris_handler *h = calloc(1, sizeof *h);
	h->lpVtbl = &h_vtbl;
	h->refs = 1;
	h->done = CreateEventW(NULL, FALSE, FALSE, NULL);
	IActivateAudioInterfaceAsyncOperation *op = NULL;
	HRESULT hr = act(L"VAD\\Process_Loopback", &ERIS_IID_IAudioClient, &pv, (IActivateAudioInterfaceCompletionHandler *)h, &op);
	if (FAILED(hr)) {
		snprintf(w->err, sizeof w->err, "asking Windows for the sound failed (0x%08lx)", (unsigned long)hr);
		h_release((IActivateAudioInterfaceCompletionHandler *)h);
		return -1;
	}
	if (WaitForSingleObject(h->done, 5000) != WAIT_OBJECT_0) {
		snprintf(w->err, sizeof w->err, "Windows didn't answer for the sound");
		IActivateAudioInterfaceAsyncOperation_Release(op);
		h_release((IActivateAudioInterfaceCompletionHandler *)h);
		return -1;
	}
	HRESULT ahr = E_FAIL;
	IUnknown *unk = NULL;
	hr = IActivateAudioInterfaceAsyncOperation_GetActivateResult(op, &ahr, &unk);
	IActivateAudioInterfaceAsyncOperation_Release(op);
	h_release((IActivateAudioInterfaceCompletionHandler *)h);
	if (FAILED(hr) || FAILED(ahr) || !unk) {
		snprintf(w->err, sizeof w->err, "Windows refused the sound by program (0x%08lx)", (unsigned long)(FAILED(hr) ? hr : ahr));
		if (unk) IUnknown_Release(unk);
		return -1;
	}
	hr = IUnknown_QueryInterface(unk, &ERIS_IID_IAudioClient, (void **)&w->client);
	IUnknown_Release(unk);
	if (FAILED(hr)) {
		snprintf(w->err, sizeof w->err, "no audio client (0x%08lx)", (unsigned long)hr);
		return -1;
	}
	WAVEFORMATEX f;
	memset(&f, 0, sizeof f);
	f.wFormatTag = WAVE_FORMAT_PCM;
	f.nChannels = 2;
	f.nSamplesPerSec = 48000;
	f.wBitsPerSample = 16;
	f.nBlockAlign = 4;
	f.nAvgBytesPerSec = 48000 * 4;
	hr = IAudioClient_Initialize(w->client, AUDCLNT_SHAREMODE_SHARED,
		AUDCLNT_STREAMFLAGS_LOOPBACK | AUDCLNT_STREAMFLAGS_EVENTCALLBACK | ERIS_AUTOCONVERTPCM | ERIS_SRC_DEFAULT_QUALITY,
		200000, 0, &f, NULL); // a 20 ms buffer
	if (FAILED(hr)) {
		snprintf(w->err, sizeof w->err, "starting the capture failed (0x%08lx)", (unsigned long)hr);
		eris_wcap_close(w);
		return -1;
	}
	w->ev = CreateEventW(NULL, FALSE, FALSE, NULL);
	IAudioClient_SetEventHandle(w->client, w->ev);
	hr = IAudioClient_GetService(w->client, &ERIS_IID_IAudioCaptureClient, (void **)&w->cap);
	if (FAILED(hr)) {
		snprintf(w->err, sizeof w->err, "no capture service (0x%08lx)", (unsigned long)hr);
		eris_wcap_close(w);
		return -1;
	}
	hr = IAudioClient_Start(w->client);
	if (FAILED(hr)) {
		snprintf(w->err, sizeof w->err, "starting failed (0x%08lx)", (unsigned long)hr);
		eris_wcap_close(w);
		return -1;
	}
	return 0;
}

// Waits up to 50 ms for sound and copies what came (up to max bytes): the
// byte count, 0 for none yet, or -1 on an error.
static int eris_wcap_read(eris_wcap *w, BYTE *buf, int max) {
	WaitForSingleObject(w->ev, 50);
	int n = 0;
	for (;;) {
		UINT32 next = 0;
		if (FAILED(IAudioCaptureClient_GetNextPacketSize(w->cap, &next))) return -1;
		if (next == 0) break;
		BYTE *data = NULL;
		UINT32 frames = 0;
		DWORD flags = 0;
		if (FAILED(IAudioCaptureClient_GetBuffer(w->cap, &data, &frames, &flags, NULL, NULL))) return -1;
		int bytes = (int)frames * 4;
		if (n + bytes > max) bytes = max - n;
		if (bytes > 0) {
			if (flags & AUDCLNT_BUFFERFLAGS_SILENT) memset(buf + n, 0, bytes);
			else memcpy(buf + n, data, bytes);
			n += bytes;
		}
		IAudioCaptureClient_ReleaseBuffer(w->cap, frames);
		if (n >= max) break;
	}
	return n;
}
*/
import "C"

import (
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// Rate, Channels: the PCM that Read gives.
const (
	Rate     = 48000
	Channels = 2
)

// Capture is a running game sound capture.
type Capture struct {
	r    *io.PipeReader
	w    *io.PipeWriter
	stop atomic.Bool
	done chan struct{}
	once sync.Once
}

// Start: on Windows a process tree is left out by Windows itself, so use
// StartExcluding.
func Start(func(pid int) bool) (*Capture, error) {
	return nil, errors.New("use StartExcluding on Windows")
}

// StartExcluding begins capturing everything but process root and its
// children (s16le, 48 kHz, stereo).
func StartExcluding(root int) (*Capture, error) {
	c := &Capture{done: make(chan struct{})}
	c.r, c.w = io.Pipe()
	opened := make(chan error, 1)
	go func() {
		// COM objects stay on the thread that made them.
		runtime.LockOSThread()
		defer close(c.done)
		w := (*C.eris_wcap)(C.calloc(1, C.size_t(unsafe.Sizeof(C.eris_wcap{}))))
		defer C.free(unsafe.Pointer(w))
		if C.eris_wcap_open(w, C.DWORD(root)) != 0 {
			opened <- errors.New(C.GoString(&w.err[0]))
			return
		}
		defer C.eris_wcap_close(w)
		opened <- nil
		buf := make([]byte, 48000*4/5) // up to 200 ms at once
		for !c.stop.Load() {
			n := C.eris_wcap_read(w, (*C.BYTE)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
			if n < 0 {
				c.w.CloseWithError(errors.New("the sound capture stopped"))
				return
			}
			if n > 0 {
				if _, err := c.w.Write(buf[:n]); err != nil {
					return
				}
			}
		}
		c.w.Close()
	}()
	// Windows should answer at once; if it hangs (seen under Wine), give up
	// on the sound rather than hold up the stream.
	select {
	case err := <-opened:
		if err != nil {
			return nil, err
		}
	case <-time.After(8 * time.Second):
		return nil, errors.New("Windows didn't start the sound capture")
	}
	return c, nil
}

// Read gives captured PCM (s16le, 48 kHz, stereo).
func (c *Capture) Read(p []byte) (int, error) { return c.r.Read(p) }

// Stop ends the capture.
func (c *Capture) Stop() {
	c.once.Do(func() {
		c.stop.Store(true)
		c.r.Close()
		<-c.done
	})
}

// ProcessTree: Windows leaves the tree out itself (StartExcluding).
func ProcessTree(int) func(int) bool { return func(int) bool { return false } }
