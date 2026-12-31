package application

import (
	"context"
	"io"
	"strings"
	"testing"

	mediadomain "github.com/korwlik23/go-api-starter/internal/modules/media/domain"
	mediaports "github.com/korwlik23/go-api-starter/internal/modules/media/ports"
	platformstorage "github.com/korwlik23/go-api-starter/internal/platform/storage"
	"github.com/stretchr/testify/require"
)

type publicImageStub struct {
	shown  bool
	mime   string
	opened int
	err    error
}

func (stub *publicImageStub) Shows(context.Context, string, string, string) (bool, error) {
	return stub.shown, nil
}

func (stub *publicImageStub) GetAsset(context.Context, string, string) (mediadomain.Asset, error) {
	return mediadomain.Asset{StorageKey: "key", MIMEType: stub.mime}, nil
}

func (stub *publicImageStub) Open(context.Context, string) (io.ReadCloser, platformstorage.ObjectInfo, error) {
	stub.opened++
	if stub.err != nil {
		return nil, platformstorage.ObjectInfo{}, stub.err
	}
	return io.NopCloser(strings.NewReader("bytes")), platformstorage.ObjectInfo{}, nil
}

func TestPublicImagesOpensOnlyImagesThatPublishedContentShows(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		shown bool
		mime  string
		want  bool
	}{{true, "image/png", true}, {false, "image/png", false}, {true, "application/pdf", false}} {
		stub := &publicImageStub{shown: test.shown, mime: test.mime}
		images, err := NewPublicImages(stub, stub, stub, "account")
		require.NoError(t, err)
		asset, body, err := images.Open(t.Context(), "translation", "asset")
		if !test.want {
			require.ErrorIs(t, err, mediaports.ErrAssetNotFound)
			require.Zero(t, stub.opened)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, test.mime, asset.MIMEType)
		content, err := io.ReadAll(body)
		require.NoError(t, err)
		require.NoError(t, body.Close())
		require.Equal(t, "bytes", string(content))
	}
}

func TestPublicImagesTreatsALostFileAsMissing(t *testing.T) {
	t.Parallel()

	stub := &publicImageStub{shown: true, mime: "image/png", err: platformstorage.ErrObjectNotFound}
	images, err := NewPublicImages(stub, stub, stub, "account")
	require.NoError(t, err)
	_, _, err = images.Open(t.Context(), "translation", "asset")
	require.ErrorIs(t, err, mediaports.ErrAssetNotFound)
}
