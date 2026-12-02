package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Life-USTC/client-core/server/openapi"
)

// UploadClient is the OpenAPI subset used to publish an attachment.
type UploadClient interface {
	CreateUpload(context.Context, openapi.CreateUploadJSONRequestBody, ...openapi.RequestEditorFn) (*http.Response, error)
	PutApiUploadsObjectWithBody(context.Context, *openapi.PutApiUploadsObjectParams, string, io.Reader, ...openapi.RequestEditorFn) (*http.Response, error)
	CompleteUpload(context.Context, openapi.CompleteUploadJSONRequestBody, ...openapi.RequestEditorFn) (*http.Response, error)
}

type UploadInput struct {
	Filename    string
	ContentType string
	Size        int64
	Body        io.ReaderAt
}

type UploadResult struct {
	Key        string
	Completion *openapi.UploadCompleteResponseSchema
}

var ErrInvalidAttachmentTarget = errors.New("invalid attachment request")

// UploadFile reserves a file, sends its bytes and commits the reservation.
// The application owns the reader. A bearer retry uses an independent reader
// for the same range, without buffering or closing an application file.
func UploadFile(ctx context.Context, client UploadClient, input UploadInput) (UploadResult, error) {
	if input.Body == nil || input.Size < 0 {
		return UploadResult{}, errors.New("invalid upload body")
	}
	var size openapi.UploadCreateRequestSchema_Size
	if err := size.FromUploadCreateRequestSchemaSize0(strconv.FormatInt(input.Size, 10)); err != nil {
		return UploadResult{}, err
	}
	var contentType *string
	if input.ContentType != "" {
		contentType = &input.ContentType
	}
	reservation, err := ReadJSONResponse[openapi.UploadCreateResponseSchema](client.CreateUpload(ctx, openapi.CreateUploadJSONRequestBody{
		Filename: input.Filename, Size: size, ContentType: contentType,
	}))
	if err != nil {
		return UploadResult{}, err
	}
	if reservation.Key == "" {
		return UploadResult{}, errors.New("server did not return an upload key")
	}
	newBody := func() *io.SectionReader {
		return io.NewSectionReader(input.Body, 0, input.Size)
	}
	putResponse, err := client.PutApiUploadsObjectWithBody(
		ctx, &openapi.PutApiUploadsObjectParams{Key: reservation.Key}, input.ContentType, newBody(),
		func(_ context.Context, request *http.Request) error {
			request.ContentLength = input.Size
			request.GetBody = nil
			// Keep this factory private to the authenticated replay. net/http
			// uses GetBody to send a request body again after a redirect.
			factory := requestBodyFactory(func() (io.ReadCloser, error) {
				return io.NopCloser(newBody()), nil
			})
			*request = *request.WithContext(context.WithValue(request.Context(), bearerReplayKey{}, factory))
			return nil
		},
	)
	if err == nil && putResponse != nil && (putResponse.StatusCode >= 300 && putResponse.StatusCode < 400 ||
		putResponse.Request != nil && putResponse.Request.Method != http.MethodPut) {
		if putResponse.Body != nil {
			_ = putResponse.Body.Close()
		}
		return UploadResult{}, errors.New("upload was redirected")
	}
	accepted, err := ReadJSONResponse[openapi.SuccessResponseSchema](putResponse, err)
	if err != nil {
		return UploadResult{}, err
	}
	if !accepted.Success {
		return UploadResult{}, errors.New("upload did not complete")
	}
	completed, err := ReadJSONResponse[openapi.UploadCompleteResponseSchema](client.CompleteUpload(ctx, openapi.CompleteUploadJSONRequestBody{
		Key: reservation.Key, Filename: input.Filename, ContentType: contentType,
	}))
	if err != nil {
		return UploadResult{}, err
	}
	return UploadResult{Key: reservation.Key, Completion: completed}, nil
}

// AttachmentRequestAllowed checks the native GET/PUT route before adding a
// bearer token. Cookie and redirect handling remain with the transport.
func AttachmentRequestAllowed(baseURL, targetURL, method string) bool {
	base, e1 := url.Parse(baseURL)
	target, e2 := url.Parse(targetURL)
	return e1 == nil && e2 == nil && sameHTTPOrigin(base, target) && (method == http.MethodGet || method == http.MethodPut)
}

// UploadReservationTarget resolves and validates a reservation's object URL.
func UploadReservationTarget(baseURL, raw, key string, size, maxSize, quota, used int64) (string, error) {
	if key == "" || size < 1 || maxSize < size || quota < 0 || used < 0 {
		return "", errors.New("invalid upload reservation")
	}
	base, baseErr := url.Parse(baseURL)
	object, objErr := url.Parse(raw)
	if baseErr != nil || objErr != nil {
		return "", errors.New("invalid upload reservation")
	}
	target := base.ResolveReference(object)
	operationsByID, err := operations()
	operation, found := operationsByID["put-api-uploads-object"]
	if err != nil || !found || strings.Contains(raw, "#") || target.Path != operation.path {
		return "", errors.New("invalid upload reservation")
	}
	name, value, found := strings.Cut(target.RawQuery, "=")
	param, nameErr := url.PathUnescape(name)
	reservedKey, valueErr := url.PathUnescape(value)
	if !found || strings.Contains(target.RawQuery, "&") || nameErr != nil || valueErr != nil || param != "key" || reservedKey != key {
		return "", errors.New("invalid upload reservation")
	}
	if !sameHTTPOrigin(base, target) {
		return "", ErrInvalidAttachmentTarget
	}
	return target.String(), nil
}
