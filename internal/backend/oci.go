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
	"regexp"
)

// Tag promotes a tested manifest within one repository. Serialize writers:
// registries don't generally support conditional tag creation.
func Tag(ctx context.Context, source, version string, apply bool) error {
	src, err := name.NewDigest(source, name.StrictValidation)
	if err != nil {
		return err
	}
	if !regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`).MatchString(version) || len(version) > 128 {
		return fmt.Errorf("expected stable vX.Y.Z tag")
	}
	dst := src.Context().Tag(version)
	opts := []remote.Option{remote.WithContext(ctx), remote.WithAuthFromKeychain(authn.DefaultKeychain)}
	check := func() error {
		got, err := remote.Get(dst, opts...)
		if err != nil {
			return err
		}
		if got.Digest.String() != src.DigestStr() {
			return fmt.Errorf("refusing to move %s from %s", dst, got.Digest)
		}
		return nil
	}
	err = check()
	var status *transport.Error
	if !errors.As(err, &status) || status.StatusCode != http.StatusNotFound {
		return err
	}
	desc, err := remote.Get(src, opts...)
	if err != nil {
		return err
	}
	if desc.Digest.String() != src.DigestStr() {
		return fmt.Errorf("source digest drift")
	}
	if !apply {
		return nil
	}
	if err := remote.Tag(dst, desc, opts...); err != nil {
		return err
	}
	return check()
}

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
