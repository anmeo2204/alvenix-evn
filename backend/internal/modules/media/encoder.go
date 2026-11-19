package media

import (
	"bytes"
	"context"
	"golang.org/x/image/draw"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type CWebPEncoder struct{ executable string }

func NewCWebPEncoder() (*CWebPEncoder, error) {
	p, e := exec.LookPath("cwebp")
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "-version")
	var output boundedBuffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return &CWebPEncoder{p}, nil
}

type boundedBuffer struct{ bytes.Buffer }

func (b *boundedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if b.Len() < 4096 {
		_, _ = b.Buffer.Write(p[:min(len(p), 4096-b.Len())])
	}
	return n, nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}
func (e *CWebPEncoder) Encode(ctx context.Context, r io.Reader) ([][]byte, error) {
	b, err := io.ReadAll(io.LimitReader(contextReader{ctx, r}, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || int64(len(b)) > MaxFileBytes {
		return nil, ErrInvalidImage
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || !dimensions(cfg.Width, cfg.Height) {
		return nil, ErrInvalidImage
	}
	img, _, err := image.Decode(contextReader{ctx, bytes.NewReader(b)})
	if err != nil {
		return nil, ErrInvalidImage
	}
	out := make([][]byte, 3)
	for i, limit := range []int{320, 1280} {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		w, h := cfg.Width, cfg.Height
		if max(w, h) > limit {
			if w >= h {
				h = max(1, h*limit/w)
				w = limit
			} else {
				w = max(1, w*limit/h)
				h = limit
			}
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		var buf bytes.Buffer
		if err = png.Encode(&buf, dst); err != nil {
			return nil, err
		}
		if int64(buf.Len()) > MaxFileBytes {
			return nil, ErrInvalidImage
		}
		out[i] = buf.Bytes()
	}
	dir, err := os.MkdirTemp("", "media-image-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	input, output := filepath.Join(dir, "input.png"), filepath.Join(dir, "output.webp")
	if err = os.WriteFile(input, out[1], 0600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, e.executable, "-quiet", "-lossless", input, "-o", output)
	var diagnostic boundedBuffer
	cmd.Stdout = &diagnostic
	cmd.Stderr = &diagnostic
	if err = cmd.Run(); err != nil {
		return nil, err
	}
	f, err := os.Open(output)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out[2], err = io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(out[2])) > MaxFileBytes {
		return nil, ErrInvalidImage
	}
	return out, nil
}
