package dg_web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/0xdevelop/dsh_go/dg_api/dg_api_common"
)

//go:embed web/dist
var dgWebFS embed.FS

func dgWebHandler() http.Handler {
	webFS, err := fs.Sub(dgWebFS, "web/dist")
	if err != nil {
		return http.HandlerFunc(dg_api_common.HomeHandler)
	}
	fileServer := http.FileServer(http.FS(webFS))
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := strings.TrimPrefix(path.Clean(request.URL.Path), "/")
		if name == "" || name == "." {
			name = "dg_index.html"
		}
		if _, statErr := fs.Stat(webFS, name); statErr != nil {
			dg_api_common.HomeHandler(writer, request)
			return
		}
		request.URL.Path = "/" + name
		fileServer.ServeHTTP(writer, request)
	})
}
