package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/services"
)

// ConnectedServices is the home services a parent connected: managing them in
// Settings and picking titles from them in Studio.
type ConnectedServices interface {
	ServiceConnections
	ServiceCatalog
	ServicePictures
}

// ServiceConnections is what Settings > Connected services does.
type ServiceConnections interface {
	Connections(ctx context.Context) ([]services.Connection, error)
	Connect(ctx context.Context, in services.Input) (services.Connection, error)
	Check(ctx context.Context, id int64) (services.Connection, error)
	Remove(ctx context.Context, id int64) error
}

// ServiceCatalog reads a connected service's titles and asks it for an address.
type ServiceCatalog interface {
	Sources(ctx context.Context, id int64) ([]services.Source, error)
	Items(ctx context.Context, id int64, filter services.ItemFilter) (services.ItemList, error)
	Item(ctx context.Context, id int64, item string) (services.Item, error)
	Streams(ctx context.Context, id int64, item string, req services.StreamRequest) (services.Streams, error)
}

// ServicePictures reads covers and source icons through this server.
type ServicePictures interface {
	Cover(ctx context.Context, id int64, item string) (services.Image, error)
	SourceIcon(ctx context.Context, id int64, source string) (services.Image, error)
}

// mountServices adds the connected-service routes. Managing a connection needs what
// managing an API key needs; the routes that read a catalog are the builder's.
func (a *accountHandlers) mountServices(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/services", a.require(true, http.HandlerFunc(a.listServices)))
	mux.Handle("POST /api/v1/services", a.require(true, http.HandlerFunc(a.connectService)))
	mux.Handle("POST /api/v1/services/{id}/check", a.require(true, http.HandlerFunc(a.checkService)))
	mux.Handle("DELETE /api/v1/services/{id}", a.require(true, http.HandlerFunc(a.removeService)))
	mux.Handle("GET /api/v1/services/{id}/sources", a.require(true, http.HandlerFunc(a.serviceSources)))
	mux.Handle("GET /api/v1/services/{id}/sources/{source}/icon", a.require(true, http.HandlerFunc(a.serviceSourceIcon)))
	mux.Handle("GET /api/v1/services/{id}/items", a.require(true, http.HandlerFunc(a.serviceItems)))
	mux.Handle("GET /api/v1/services/{id}/items/{item}", a.require(true, http.HandlerFunc(a.serviceItem)))
	mux.Handle("GET /api/v1/services/{id}/items/{item}/cover", a.require(true, http.HandlerFunc(a.serviceCover)))
	mux.Handle("POST /api/v1/services/{id}/items/{item}/streams", a.require(true, http.HandlerFunc(a.serviceStreams)))
}

func (a *accountHandlers) servicesReady(w http.ResponseWriter) bool {
	if a.opts.Services == nil {
		apiError(w, http.StatusServiceUnavailable, "services_unavailable")
		return false
	}
	return true
}

func (a *accountHandlers) serviceID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !a.servicesReady(w) {
		return 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusNotFound, "service_connection_not_found")
		return 0, false
	}
	return id, true
}

func (a *accountHandlers) listServices(w http.ResponseWriter, r *http.Request) {
	if !a.servicesReady(w) {
		return
	}
	connections, err := a.opts.Services.Connections(r.Context())
	if err != nil {
		serviceError(w, err)
		return
	}
	list := ServiceList{Services: make([]ServiceConnection, 0, len(connections)), Max: services.MaxConnections}
	for _, c := range connections {
		list.Services = append(list.Services, serviceConnectionView(c))
	}
	replyJSON(w, http.StatusOK, list)
}

func (a *accountHandlers) connectService(w http.ResponseWriter, r *http.Request) {
	var input ServiceInput
	if !a.servicesReady(w) || !readJSON(w, r, &input) {
		return
	}
	connection, err := a.opts.Services.Connect(r.Context(), services.Input{Address: input.Address, Key: input.Key, Name: input.Name})
	if err != nil {
		serviceError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, serviceConnectionView(connection))
}

// checkService asks the service what it is again; the reply carries the result either way.
func (a *accountHandlers) checkService(w http.ResponseWriter, r *http.Request) {
	id, ok := a.serviceID(w, r)
	var input struct{}
	if !ok || !readJSON(w, r, &input) {
		return
	}
	connection, err := a.opts.Services.Check(r.Context(), id)
	if err != nil {
		serviceError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, serviceConnectionView(connection))
}

func (a *accountHandlers) removeService(w http.ResponseWriter, r *http.Request) {
	id, ok := a.serviceID(w, r)
	if !ok {
		return
	}
	if err := a.opts.Services.Remove(r.Context(), id); err != nil {
		serviceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *accountHandlers) serviceSources(w http.ResponseWriter, r *http.Request) {
	id, ok := a.serviceID(w, r)
	if !ok {
		return
	}
	sources, err := a.opts.Services.Sources(r.Context(), id)
	if err != nil {
		serviceError(w, err)
		return
	}
	out := ServiceSources{Sources: make([]ServiceSource, 0, len(sources))}
	for _, s := range sources {
		out.Sources = append(out.Sources, serviceSourceView(id, s))
	}
	replyJSON(w, http.StatusOK, out)
}

// serviceItems lists a service's titles, all of them or ?source= and ?kind= of them. A
// long list takes several calls to the service, so it may write past the usual deadline.
func (a *accountHandlers) serviceItems(w http.ResponseWriter, r *http.Request) {
	id, ok := a.serviceID(w, r)
	if !ok {
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	query := r.URL.Query()
	list, err := a.opts.Services.Items(r.Context(), id, services.ItemFilter{Source: query.Get("source"), Kind: query.Get("kind")})
	if err != nil {
		serviceError(w, err)
		return
	}
	out := ServiceItems{Items: make([]ServiceItem, 0, len(list.Items)), Truncated: list.Truncated, Max: services.MaxItems}
	for _, item := range list.Items {
		out.Items = append(out.Items, serviceItemView(id, item))
	}
	replyCompressedJSON(w, r, http.StatusOK, out)
}

func (a *accountHandlers) serviceItem(w http.ResponseWriter, r *http.Request) {
	id, ok := a.serviceID(w, r)
	if !ok {
		return
	}
	item, err := a.opts.Services.Item(r.Context(), id, r.PathValue("item"))
	if err != nil {
		serviceError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, serviceItemDetailView(id, item))
}

func (a *accountHandlers) serviceCover(w http.ResponseWriter, r *http.Request) {
	a.servicePicture(w, r, func(id int64) (services.Image, error) {
		return a.opts.Services.Cover(r.Context(), id, r.PathValue("item"))
	})
}

func (a *accountHandlers) serviceSourceIcon(w http.ResponseWriter, r *http.Request) {
	a.servicePicture(w, r, func(id int64) (services.Image, error) {
		return a.opts.Services.SourceIcon(r.Context(), id, r.PathValue("source"))
	})
}

// servicePicture answers a picture a service sent as a picture and nothing more: its
// checked type, never sniffed, in a sandbox, and not kept by the browser.
func (a *accountHandlers) servicePicture(w http.ResponseWriter, r *http.Request, read func(id int64) (services.Image, error)) {
	id, ok := a.serviceID(w, r)
	if !ok {
		return
	}
	image, err := read(id)
	if err != nil {
		serviceError(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", image.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(image.Data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(image.Data)
}

// serviceStreams asks the service for a title's address and answers it for the draft. The
// address may be a secret, so this is the only answer that carries it and nothing logs it.
func (a *accountHandlers) serviceStreams(w http.ResponseWriter, r *http.Request) {
	id, ok := a.serviceID(w, r)
	var input ServiceStreamsRequest
	if !ok || !readJSON(w, r, &input) {
		return
	}
	streams, err := a.opts.Services.Streams(r.Context(), id, r.PathValue("item"), services.StreamRequest{Listener: input.Listener, Layout: input.Layout})
	if err != nil {
		serviceError(w, err)
		return
	}
	out := ServiceStreams{Streams: make([]ServiceStream, 0, len(streams))}
	for _, s := range streams {
		out.Streams = append(out.Streams, ServiceStream{Title: s.Title, URL: s.URL, Format: s.Format})
	}
	replyJSON(w, http.StatusOK, out)
}

// serviceError answers a failure as a short code. A call the service refused or did not
// answer becomes "service_" and the reason; nothing the service said is passed on.
func serviceError(w http.ResponseWriter, err error) {
	var failure services.Failure
	switch {
	case errors.As(err, &failure) && failure.Code == services.FailNotFound:
		apiError(w, http.StatusNotFound, "service_"+failure.Code)
	case errors.As(err, &failure) && failure.Code == services.FailPreparing:
		w.Header().Set("Retry-After", strconv.Itoa(int(failure.Wait.Seconds())))
		replyJSON(w, http.StatusConflict, copyPreparing(failure)) // not a fault: ask again
	case errors.As(err, &failure):
		apiError(w, http.StatusBadGateway, "service_"+failure.Code)
	case errors.Is(err, services.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_service")
	case errors.Is(err, services.ErrNotFound):
		apiError(w, http.StatusNotFound, "service_connection_not_found")
	case errors.Is(err, services.ErrTooMany):
		apiError(w, http.StatusConflict, "too_many_services")
	default:
		apiError(w, http.StatusServiceUnavailable, "services_unavailable")
	}
}
