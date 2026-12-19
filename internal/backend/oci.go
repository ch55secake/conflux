package backend

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"net/http"
)

// Copy only accepts immutable references, including for the destination.
func Copy(ctx context.Context, source, destination string, apply bool) error {
	src, e := name.NewDigest(source, name.StrictValidation)
	if e != nil {
		return e
	}
	dst, e := name.NewDigest(destination, name.StrictValidation)
	if e != nil {
		return e
	}
	if src.DigestStr() != dst.DigestStr() {
		return fmt.Errorf("destination digest differs")
	}
	opts := []remote.Option{remote.WithContext(ctx), remote.WithAuthFromKeychain(authn.DefaultKeychain)}
	verify := func() error {
		desc, e := remote.Get(dst, opts...)
		if e != nil {
			return e
		}
		if desc.Digest.String() != src.DigestStr() {
			return fmt.Errorf("registry digest drift")
		}
		return nil
	}
	e = verify()
	if e == nil {
		return nil
	}
	var status *transport.Error
	if !errors.As(e, &status) || status.StatusCode != http.StatusNotFound {
		return e
	}
	desc, e := remote.Get(src, opts...)
	if e != nil {
		return e
	}
	if desc.Digest.String() != src.DigestStr() {
		return fmt.Errorf("source digest drift")
	}
	if !apply {
		return nil
	}
	if desc.MediaType.IsIndex() {
		index, e := desc.ImageIndex()
		if e != nil {
			return e
		}
		if e = remote.WriteIndex(dst, index, opts...); e != nil {
			return e
		}
	} else {
		image, e := desc.Image()
		if e != nil {
			return e
		}
		if e = remote.Write(dst, image, opts...); e != nil {
			return e
		}
	}
	return verify()
}
