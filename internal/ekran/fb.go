package ekran

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Çekirdeğin <linux/fb.h>, <linux/kd.h> ve <linux/vt.h> sabitleri.
const (
	fbioGetVScreenInfo = 0x4600
	kdSetMode          = 0x4B3A
	kdText             = 0
	kdGraphics         = 1
	vtSetMode          = 0x5602
	vtGetState         = 0x5603
	vtRelDisp          = 0x5605
	vtAuto             = 0
	vtProcess          = 1
	vtAckAcq           = 2
)

type fbBits struct{ Offset, Length, MsbRight uint32 }

// fbVar, struct fb_var_screeninfo'dur (160 bayt).
type fbVar struct {
	XRes, YRes, XVirt, YVirt, XOff, YOff uint32
	BPP, Gray                            uint32
	Red, Green, Blue, Transp             fbBits
	_                                    [20]uint32
}

// Framebuffer, netbook'un gerçek ekranıdır.
type Framebuffer struct {
	mem    []byte
	stride int
	base   int // sol üst köşemizin bayt adresi
	info   fbVar
}

func ioctl(fd uintptr, req uintptr, p unsafe.Pointer) error {
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, fd, req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

func OpenFramebuffer() (*Framebuffer, error) {
	f, err := os.OpenFile("/dev/fb0", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("ekran belleği açılamadı: %w", err)
	}
	defer f.Close()
	fb := &Framebuffer{}
	if err := ioctl(f.Fd(), fbioGetVScreenInfo, unsafe.Pointer(&fb.info)); err != nil {
		return nil, fmt.Errorf("ekran bilgisi okunamadı: %w", err)
	}
	v := &fb.info
	b, err := os.ReadFile("/sys/class/graphics/fb0/stride")
	if err != nil {
		return nil, err
	}
	if fb.stride, err = strconv.Atoi(strings.TrimSpace(string(b))); err != nil {
		return nil, err
	}
	if v.BPP != 32 && v.BPP != 16 {
		return nil, fmt.Errorf("beklenmeyen renk derinliği: %s", fb.Describe())
	}
	if v.XRes < PixelW || v.YRes < PixelH {
		return nil, fmt.Errorf("ekran küçük: %s, en az %dx%d lazım", fb.Describe(), PixelW, PixelH)
	}
	fb.mem, err = unix.Mmap(int(f.Fd()), 0, fb.stride*int(v.YOff+v.YRes), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, fmt.Errorf("ekran belleği bağlanamadı: %w", err)
	}
	x := int(v.XOff) + (int(v.XRes)-PixelW)/2
	y := int(v.YOff) + (int(v.YRes)-PixelH)/2
	fb.base = y*fb.stride + x*int(v.BPP/8)
	return fb, nil
}

func (f *Framebuffer) Describe() string {
	return fmt.Sprintf("%dx%d, %d bit", f.info.XRes, f.info.YRes, f.info.BPP)
}

// Black, kenarlar dahil bütün ekranı karartır.
func (f *Framebuffer) Black() { clear(f.mem[int(f.info.YOff)*f.stride:]) }

func (f *Framebuffer) Close() error { return unix.Munmap(f.mem) }

func (f *Framebuffer) Cell(col, row int, px *[cellW * cellH]uint32) {
	v := &f.info
	pack := func(c uint32) uint32 {
		return (c>>16&255)>>(8-v.Red.Length)<<v.Red.Offset |
			(c>>8&255)>>(8-v.Green.Length)<<v.Green.Offset |
			(c&255)>>(8-v.Blue.Length)<<v.Blue.Offset
	}
	plain := v.BPP == 32 && v.Red.Offset == 16 && v.Green.Offset == 8 && v.Blue.Offset == 0
	at := f.base + row*cellH*f.stride + col*cellW*int(v.BPP/8)
	for y := 0; y < cellH; y++ {
		src := px[y*cellW:][:cellW]
		if v.BPP == 32 {
			dst := (*[cellW]uint32)(unsafe.Pointer(&f.mem[at : at+cellW*4][0]))
			if plain {
				copy(dst[:], src)
			} else {
				for i, c := range src {
					dst[i] = pack(c)
				}
			}
		} else {
			dst := (*[cellW]uint16)(unsafe.Pointer(&f.mem[at : at+cellW*2][0]))
			for i, c := range src {
				dst[i] = uint16(pack(c))
			}
		}
		at += f.stride
	}
}

// Console, ekranın bağlı olduğu metin konsoludur (tty). Biz çizerken
// çekirdeğin üstümüze yazı yazmasını engeller, çıkarken geri verir.
type Console struct {
	f     *os.File
	num   uint16
	saved *unix.Termios
	gecis chan os.Signal // Ctrl+Alt+F2 gibi konsol geçişleri
	arka  bool           // şu an başka konsol ekranda
}

type vtMode struct {
	Mode, Waitv           uint8
	Relsig, Acqsig, Frsig int16
}

// OpenConsole, yolu verilen konsolu açar; boşsa o an ekranda olanı.
func OpenConsole(path string) (*Console, error) {
	if path == "" {
		b, err := os.ReadFile("/sys/class/tty/tty0/active")
		if err != nil {
			return nil, err
		}
		path = "/dev/" + strings.TrimSpace(string(b))
	}
	f, err := os.OpenFile(path, os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, fmt.Errorf("konsol açılamadı: %w", err)
	}
	c := &Console{f: f}
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		f.Close()
		return nil, err
	}
	if c.num = uint16(unix.Minor(uint64(st.Rdev))); unix.Major(uint64(st.Rdev)) != 4 || c.num == 0 || c.num > 63 {
		f.Close()
		return nil, errors.New(path + " bir ekran konsolu değil")
	}
	if err := unix.IoctlSetInt(int(f.Fd()), kdSetMode, kdGraphics); err != nil {
		f.Close()
		return nil, fmt.Errorf("konsol grafik moda geçmedi: %w", err)
	}
	// Çekirdek grafik moddaki konsoldan geçişe ancak program izin verirse
	// bırakır: geçişte SIGUSR1, dönüşte SIGUSR2 yollar (Visible'da cevaplanır).
	c.gecis = make(chan os.Signal, 4)
	signal.Notify(c.gecis, unix.SIGUSR1, unix.SIGUSR2)
	m := vtMode{Mode: vtProcess, Relsig: int16(unix.SIGUSR1), Acqsig: int16(unix.SIGUSR2)}
	if err := ioctl(f.Fd(), vtSetMode, unsafe.Pointer(&m)); err != nil {
		c.Close()
		return nil, fmt.Errorf("konsol geçişi ayarlanamadı: %w", err)
	}
	var vs struct{ Active, Signal, State uint16 }
	if ioctl(f.Fd(), vtGetState, unsafe.Pointer(&vs)) == nil {
		c.arka = vs.Active != c.num
	}
	return c, nil
}

// RawKeys, basılan tuşları tek tek okur. Sadece servis kullanır: deneme
// sırasında konsoldaki giriş ekranının tuşlarını çalmayız.
func (c *Console) RawKeys() (<-chan byte, error) {
	fd := int(c.f.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	t := *old
	t.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG
	t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &t); err != nil {
		return nil, err
	}
	c.saved = old
	ch := make(chan byte, 256)
	go func() {
		var b [1]byte
		for {
			if n, err := unix.Read(fd, b[:]); err == unix.EINTR {
				continue
			} else if err != nil || n == 0 {
				return
			}
			select {
			case ch <- b[0]:
			default:
			}
		}
	}()
	return ch, nil
}

// Visible, konsolumuz şu an ekranda mı. Bekleyen konsol geçişlerine de izin
// verir, o yüzden her karede çağrılmalıdır.
func (c *Console) Visible() bool {
	for {
		select {
		case sig := <-c.gecis:
			c.arka = sig == unix.SIGUSR1
			cevap := vtAckAcq
			if c.arka {
				cevap = 1
			}
			unix.IoctlSetInt(int(c.f.Fd()), vtRelDisp, cevap)
		default:
			return !c.arka
		}
	}
}

func (c *Console) Close() error {
	fd := int(c.f.Fd())
	if c.saved != nil {
		unix.IoctlSetTermios(fd, unix.TCSETS, c.saved)
	}
	if c.gecis != nil {
		signal.Stop(c.gecis)
		m := vtMode{Mode: vtAuto}
		ioctl(c.f.Fd(), vtSetMode, unsafe.Pointer(&m))
	}
	return unix.IoctlSetInt(fd, kdSetMode, kdText)
}
