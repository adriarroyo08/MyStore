package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testToken = "secret"

func newTestServer(t *testing.T, maxUpload int64) (*httptest.Server, *Store) {
	t.Helper()
	s := newTestStore(t)
	srv := httptest.NewServer(NewHandler(s, testToken, maxUpload))
	t.Cleanup(srv.Close)
	return srv, s
}

func do(t *testing.T, method, url, token string, body io.Reader, contentType string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, body)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func uploadWith(t *testing.T, srv *httptest.Server, token, fixtureName, channel, notes, description string) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if channel != "" {
		w.WriteField("channel", channel)
	}
	if notes != "" {
		w.WriteField("notes", notes)
	}
	if description != "" {
		w.WriteField("description", description)
	}
	fw, _ := w.CreateFormFile("apk", fixtureName)
	data, _ := os.ReadFile(filepath.Join("testdata", fixtureName))
	fw.Write(data)
	w.Close()
	return do(t, "POST", srv.URL+"/api/apps", token, &buf, w.FormDataContentType())
}

func upload(t *testing.T, srv *httptest.Server, token, fixtureName string) *http.Response {
	t.Helper()
	return uploadWith(t, srv, token, fixtureName, "", "notas", "")
}

func listApps(t *testing.T, srv *httptest.Server, query string) []map[string]any {
	t.Helper()
	res := do(t, "GET", srv.URL+"/api/apps"+query, "", nil, "")
	var apps []map[string]any
	if err := json.NewDecoder(res.Body).Decode(&apps); err != nil {
		t.Fatal(err)
	}
	return apps
}

func errorMessage(t *testing.T, res *http.Response) string {
	t.Helper()
	var body struct{ Error string }
	json.NewDecoder(res.Body).Decode(&body)
	return body.Error
}

func TestUploadRequiresToken(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	for _, tok := range []string{"", "wrong"} {
		if res := upload(t, srv, tok, "phone-v1.apk"); res.StatusCode != 401 {
			t.Errorf("token %q: status %d", tok, res.StatusCode)
		}
	}
	if apps := listApps(t, srv, ""); len(apps) != 0 {
		t.Errorf("apps = %v", apps)
	}
}

func TestUploadAndList(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	if res := upload(t, srv, testToken, "phone-v1.apk"); res.StatusCode != 201 {
		t.Fatalf("status %d: %s", res.StatusCode, errorMessage(t, res))
	}
	apps := listApps(t, srv, "?type=phone")
	if len(apps) != 1 || apps[0]["apkUrl"] != "/api/apps/com.example.demo-phone/apk" || apps[0]["notes"] != "notas" {
		t.Errorf("apps = %v", apps)
	}
	if apps := listApps(t, srv, "?type=watch"); len(apps) != 0 {
		t.Errorf("watch apps = %v", apps)
	}
}

func TestUploadErrors(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	if res := upload(t, srv, testToken, "not-an-apk.apk"); res.StatusCode != 400 || errorMessage(t, res) == "" {
		t.Errorf("invalid: status %d", res.StatusCode)
	}
	upload(t, srv, testToken, "phone-v1.apk")
	if res := upload(t, srv, testToken, "phone-v1.apk"); res.StatusCode != 409 || errorMessage(t, res) == "" {
		t.Errorf("not newer: status %d", res.StatusCode)
	}
	if res := upload(t, srv, testToken, "phone-v2-otherkey.apk"); res.StatusCode != 409 {
		t.Errorf("other key: status %d", res.StatusCode)
	}
	res := do(t, "POST", srv.URL+"/api/apps", testToken, strings.NewReader("x"), "text/plain")
	if res.StatusCode != 400 {
		t.Errorf("no multipart: status %d", res.StatusCode)
	}
}

func TestUploadTooBig(t *testing.T) {
	srv, _ := newTestServer(t, 1024)
	if res := upload(t, srv, testToken, "phone-v1.apk"); res.StatusCode != 413 {
		t.Errorf("status %d", res.StatusCode)
	}
}

func TestDownloadAPK(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	res := do(t, "GET", srv.URL+"/api/apps/com.example.demo-phone/apk", "", nil, "")
	got, _ := io.ReadAll(res.Body)
	want, _ := os.ReadFile("testdata/phone-v1.apk")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/vnd.android.package-archive" || !bytes.Equal(got, want) {
		t.Errorf("status %d, type %q, %d bytes", res.StatusCode, res.Header.Get("Content-Type"), len(got))
	}
	if cd := res.Header.Get("Content-Disposition"); !strings.Contains(cd, "com.example.demo-1.0.apk") {
		t.Errorf("Content-Disposition %q", cd)
	}
}

func TestIcons(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "noicon-v1.apk")
	upload(t, srv, testToken, "phone-v1.apk")
	for _, id := range []string{"com.example.noicon-phone", "com.example.demo-phone"} {
		res := do(t, "GET", srv.URL+"/api/apps/"+id+"/icon", "", nil, "")
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || !bytes.HasPrefix(body, pngMagic) {
			t.Errorf("%s: status %d", id, res.StatusCode)
		}
	}
}

func TestPatchAndDelete(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	app := srv.URL + "/api/apps/com.example.demo-phone"
	if res := do(t, "PATCH", app, "", strings.NewReader(`{"description":"x"}`), "application/json"); res.StatusCode != 401 {
		t.Errorf("patch no token: %d", res.StatusCode)
	}
	if res := do(t, "PATCH", app, testToken, strings.NewReader(`{"description":"hola"}`), "application/json"); res.StatusCode != 200 {
		t.Errorf("patch: %d", res.StatusCode)
	}
	if apps := listApps(t, srv, ""); apps[0]["description"] != "hola" || apps[0]["notes"] != "notas" {
		t.Errorf("apps = %v", apps)
	}
	if res := do(t, "DELETE", app, "", nil, ""); res.StatusCode != 401 {
		t.Errorf("delete no token: %d", res.StatusCode)
	}
	if res := do(t, "DELETE", app, testToken, nil, ""); res.StatusCode != 204 {
		t.Errorf("delete: %d", res.StatusCode)
	}
	if res := do(t, "GET", app+"/apk", "", nil, ""); res.StatusCode != 404 {
		t.Errorf("after delete: %d", res.StatusCode)
	}
}

func TestTraversal(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	for _, p := range []string{"/api/apps/..%2F..%2Fetc-phone/apk", "/api/apps/..%5C..%5Cetc-phone/icon"} {
		if res := do(t, "GET", srv.URL+p, "", nil, ""); res.StatusCode != 404 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}

func TestServesAdminPage(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	res := do(t, "GET", srv.URL+"/", "", nil, "")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") || !bytes.Contains(body, []byte("MyStore")) {
		t.Errorf("status %d, type %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res := do(t, "GET", srv.URL+"/nope", "", nil, ""); res.StatusCode != 404 {
		t.Errorf("unknown path: %d", res.StatusCode)
	}
}

func pngBytes(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func postShot(t *testing.T, srv *httptest.Server, token string, data []byte) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("image", "shot.png")
	fw.Write(data)
	w.Close()
	return do(t, "POST", srv.URL+"/api/apps/com.example.demo-phone/screenshots", token, &buf, w.FormDataContentType())
}

func shotURLs(t *testing.T, res *http.Response) []any {
	t.Helper()
	var a map[string]any
	if err := json.NewDecoder(res.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	return a["screenshots"].([]any)
}

func TestScreenshots(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	if apps := listApps(t, srv, ""); len(apps[0]["screenshots"].([]any)) != 0 {
		t.Errorf("screenshots = %v", apps[0]["screenshots"])
	}
	if res := postShot(t, srv, "", pngBytes(8, 8)); res.StatusCode != 401 {
		t.Errorf("no token: %d", res.StatusCode)
	}
	if res := postShot(t, srv, testToken, pngBytes(8, 8)); res.StatusCode != 201 {
		t.Fatalf("post: %d", res.StatusCode)
	}
	res := postShot(t, srv, testToken, pngBytes(16, 16))
	urls := shotURLs(t, res)
	if res.StatusCode != 201 || len(urls) != 2 || urls[1] != "/api/apps/com.example.demo-phone/screenshots/2" {
		t.Fatalf("urls = %v", urls)
	}
	get := do(t, "GET", srv.URL+urls[0].(string), "", nil, "")
	if body, _ := io.ReadAll(get.Body); get.StatusCode != 200 || get.Header.Get("Content-Type") != "image/png" || !bytes.Equal(body, pngBytes(8, 8)) {
		t.Errorf("get: %d %q", get.StatusCode, get.Header.Get("Content-Type"))
	}
	base := srv.URL + "/api/apps/com.example.demo-phone/screenshots/"
	if res := do(t, "DELETE", base+"1", "", nil, ""); res.StatusCode != 401 {
		t.Errorf("delete no token: %d", res.StatusCode)
	}
	res = do(t, "DELETE", base+"1", testToken, nil, "")
	if urls := shotURLs(t, res); res.StatusCode != 200 || len(urls) != 1 {
		t.Fatalf("delete: %d %v", res.StatusCode, urls)
	}
	// la que era la 2 ahora es la 1
	get = do(t, "GET", base+"1", "", nil, "")
	if body, _ := io.ReadAll(get.Body); !bytes.Equal(body, pngBytes(16, 16)) {
		t.Error("renumbering lost the second image")
	}
	for _, n := range []string{"0", "2", "-1", "x", "01", "1.png", "..%2Fmeta.json", "999999999999999999999"} {
		if res := do(t, "GET", base+n, "", nil, ""); res.StatusCode != 404 {
			t.Errorf("GET %s: %d", n, res.StatusCode)
		}
		if res := do(t, "DELETE", base+n, testToken, nil, ""); res.StatusCode != 404 {
			t.Errorf("DELETE %s: %d", n, res.StatusCode)
		}
	}
}

func TestScreenshotErrors(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	for name, data := range map[string][]byte{"text": []byte("hola"), "huge": pngBytes(4097, 1), "empty": nil} {
		if res := postShot(t, srv, testToken, data); res.StatusCode != 400 || errorMessage(t, res) == "" {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	if res := postShot(t, srv, testToken, append(pngBytes(8, 8), make([]byte, 5<<20)...)); res.StatusCode != 413 {
		t.Errorf("too big: %d", res.StatusCode)
	}
	for i := 0; i < 8; i++ {
		if res := postShot(t, srv, testToken, pngBytes(8, 8)); res.StatusCode != 201 {
			t.Fatalf("shot %d: %d", i, res.StatusCode)
		}
	}
	if res := postShot(t, srv, testToken, pngBytes(8, 8)); res.StatusCode != 409 {
		t.Errorf("ninth: %d", res.StatusCode)
	}
	res := do(t, "POST", srv.URL+"/api/apps/com.example.nope-phone/screenshots", testToken, strings.NewReader("x"), "text/plain")
	if res.StatusCode != 400 && res.StatusCode != 404 {
		t.Errorf("unknown app: %d", res.StatusCode)
	}
}

func TestScreenshotsSurviveUpgradeAndDelete(t *testing.T) {
	srv, s := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	postShot(t, srv, testToken, pngBytes(8, 8))
	if res := upload(t, srv, testToken, "phone-v2.apk"); res.StatusCode != 201 {
		t.Fatalf("v2: %d", res.StatusCode)
	}
	apps := listApps(t, srv, "")
	if len(apps[0]["screenshots"].([]any)) != 1 {
		t.Fatalf("screenshots = %v", apps[0]["screenshots"])
	}
	get := do(t, "GET", srv.URL+"/api/apps/com.example.demo-phone/screenshots/1", "", nil, "")
	if body, _ := io.ReadAll(get.Body); get.StatusCode != 200 || !bytes.Equal(body, pngBytes(8, 8)) {
		t.Errorf("after upgrade: %d", get.StatusCode)
	}
	do(t, "DELETE", srv.URL+"/api/apps/com.example.demo-phone", testToken, nil, "")
	if _, err := os.Stat(filepath.Join(s.apps, "com.example.demo-phone")); err == nil {
		t.Error("app dir survived delete")
	}
}

func putIcon(t *testing.T, srv *httptest.Server, token, id string, data []byte) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("image", "icon.png")
	fw.Write(data)
	w.Close()
	return do(t, "PUT", srv.URL+"/api/apps/"+id+"/icon", token, &buf, w.FormDataContentType())
}

func TestCustomIcon(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	const id = "com.example.noicon-phone"
	upload(t, srv, testToken, "noicon-v1.apk")
	if res := putIcon(t, srv, "", id, pngBytes(8, 8)); res.StatusCode != 401 {
		t.Errorf("sin token: %d", res.StatusCode)
	}
	res := putIcon(t, srv, testToken, id, pngBytes(300, 200))
	var a map[string]any
	json.NewDecoder(res.Body).Decode(&a)
	if res.StatusCode != 200 || a["hasIcon"] != true {
		t.Fatalf("put: %d %v", res.StatusCode, a)
	}
	get := do(t, "GET", srv.URL+"/api/apps/"+id+"/icon", "", nil, "")
	body, _ := io.ReadAll(get.Body)
	cfg, err := png.DecodeConfig(bytes.NewReader(body))
	if err != nil || cfg.Width != iconSize || cfg.Height != iconSize {
		t.Fatalf("icono servido: %v %+v", err, cfg)
	}
	if bytes.Equal(body, genericIcon) {
		t.Error("sirve el icono genérico")
	}
	// una APK nueva sin icono conserva el personalizado
	if res := upload(t, srv, testToken, "noicon-v2.apk"); res.StatusCode != 201 {
		t.Fatalf("v2: %d", res.StatusCode)
	}
	if apps := listApps(t, srv, ""); apps[0]["hasIcon"] != true {
		t.Error("hasIcon perdido tras subir v2")
	}
	get = do(t, "GET", srv.URL+"/api/apps/"+id+"/icon", "", nil, "")
	if again, _ := io.ReadAll(get.Body); !bytes.Equal(again, body) {
		t.Error("icono distinto tras subir v2")
	}
}

func TestCustomIconErrors(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "noicon-v1.apk")
	const id = "com.example.noicon-phone"
	for name, data := range map[string][]byte{"basura": []byte("nope"), "enorme": pngBytes(4097, 1)} {
		if res := putIcon(t, srv, testToken, id, data); res.StatusCode != 400 || errorMessage(t, res) == "" {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	if res := putIcon(t, srv, testToken, id, append(pngBytes(8, 8), make([]byte, 2<<20)...)); res.StatusCode != 413 {
		t.Errorf("grande: %d", res.StatusCode)
	}
	if res := putIcon(t, srv, testToken, "com.example.nope-phone", pngBytes(8, 8)); res.StatusCode != 404 {
		t.Errorf("desconocida: %d", res.StatusCode)
	}
}

func TestApkIconWinsOverCustom(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	const id = "com.example.demo-phone"
	upload(t, srv, testToken, "phone-v1.apk")
	putIcon(t, srv, testToken, id, pngBytes(8, 8))
	upload(t, srv, testToken, "phone-v2.apk")
	apps := listApps(t, srv, "")
	if apps[0]["customIcon"] == true {
		t.Error("customIcon no se limpió")
	}
}

func TestVersionHistory(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	if res := upload(t, srv, testToken, "phone-v2.apk"); res.StatusCode != 201 {
		t.Fatalf("v2: %d", res.StatusCode)
	}
	apps := listApps(t, srv, "")
	vs, _ := apps[0]["versions"].([]any)
	if len(vs) != 1 {
		t.Fatalf("versions = %v", apps[0]["versions"])
	}
	v := vs[0].(map[string]any)
	if v["versionCode"] != float64(1) || v["apkUrl"] != "/api/apps/com.example.demo-phone/versions/1/apk" || v["notes"] != "notas" {
		t.Errorf("version = %v", v)
	}
	res := do(t, "GET", srv.URL+"/api/apps/com.example.demo-phone/versions/1/apk", "", nil, "")
	got, _ := io.ReadAll(res.Body)
	want, _ := os.ReadFile("testdata/phone-v1.apk")
	if res.StatusCode != 200 || !bytes.Equal(got, want) {
		t.Errorf("old apk: status %d, %d bytes", res.StatusCode, len(got))
	}
	for _, p := range []string{"versions/2/apk", "versions/9/apk", "versions/x/apk"} {
		if res := do(t, "GET", srv.URL+"/api/apps/com.example.demo-phone/"+p, "", nil, ""); res.StatusCode != 404 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}

func TestVersionHistoryIsCapped(t *testing.T) {
	defer func(n int) { maxVersions = n }(maxVersions)
	maxVersions = 0
	srv, s := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	upload(t, srv, testToken, "phone-v2.apk")
	if a, _ := s.Get("com.example.demo-phone"); len(a.Versions) != 0 {
		t.Errorf("versions = %v", a.Versions)
	}
	if _, err := os.Stat(filepath.Join(s.apps, "com.example.demo-phone", "versions", "1.apk")); err == nil {
		t.Error("old apk kept beyond the cap")
	}
}

func TestZeroHistoryKeepsCurrentBeta(t *testing.T) {
	defer func(n int) { maxVersions = n }(maxVersions)
	maxVersions = 0

	assertReloadedBeta := func(t *testing.T, root, id string, wantStable, wantBeta int64, wantNotes string, wantBytes []byte) {
		t.Helper()
		reloaded, err := NewStore(root)
		if err != nil {
			t.Fatal(err)
		}
		a, err := reloaded.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if a.VersionCode != wantStable || len(a.Versions) != 0 {
			t.Errorf("estable = %d, historial = %v", a.VersionCode, a.Versions)
		}
		if a.Beta == nil || a.Beta.VersionCode != wantBeta || a.Beta.Notes != wantNotes {
			t.Fatalf("beta tras recargar = %+v", a.Beta)
		}

		restarted := httptest.NewServer(NewHandler(reloaded, testToken, 1<<20))
		defer restarted.Close()
		res := do(t, "GET", restarted.URL+"/api/apps/"+id+"/beta/apk", "", nil, "")
		got, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK || !bytes.Equal(got, wantBytes) {
			t.Errorf("descarga beta v%d: %d, %d bytes", wantBeta, res.StatusCode, len(got))
		}
	}

	const phoneID = "com.example.demo-phone"
	srv, s := newTestServer(t, 1<<20)
	if res := upload(t, srv, testToken, "phone-v1.apk"); res.StatusCode != http.StatusCreated {
		t.Fatalf("estable: %d %s", res.StatusCode, errorMessage(t, res))
	}
	if res := uploadBeta(t, srv, "phone-v2.apk"); res.StatusCode != http.StatusCreated {
		t.Fatalf("beta: %d %s", res.StatusCode, errorMessage(t, res))
	}
	srv.Close()
	wantPhone, err := os.ReadFile("testdata/phone-v2.apk")
	if err != nil {
		t.Fatal(err)
	}
	assertReloadedBeta(t, s.root, phoneID, 1, 2, "notas beta", wantPhone)

	// Subir una nueva estable (v2) con beta v3 activa ejercita de verdad maxVersions=0 al recortar v1.
	const iosID = "com.example.ios-ios"
	srv2, s2 := newTestServer(t, 1<<20)
	v1 := xmlIPA(t, "com.example.ios", "1.0", "1", nil)
	v2 := xmlIPA(t, "com.example.ios", "2.0", "2", nil)
	v3 := xmlIPA(t, "com.example.ios", "3.0", "3", nil)
	wantIOS, err := os.ReadFile(v3)
	if err != nil {
		t.Fatal(err)
	}
	if res := uploadIPAChannel(t, srv2, v1, "estable v1", "stable"); res.StatusCode != http.StatusCreated {
		t.Fatalf("estable v1: %d %s", res.StatusCode, errorMessage(t, res))
	}
	if res := uploadIPAChannel(t, srv2, v3, "notas beta", "beta"); res.StatusCode != http.StatusCreated {
		t.Fatalf("beta v3: %d %s", res.StatusCode, errorMessage(t, res))
	}
	if res := uploadIPAChannel(t, srv2, v2, "estable v2", "stable"); res.StatusCode != http.StatusCreated {
		t.Fatalf("estable v2: %d %s", res.StatusCode, errorMessage(t, res))
	}
	srv2.Close()
	if _, err := os.Stat(filepath.Join(s2.apps, iosID, "versions", "1.apk")); !os.IsNotExist(err) {
		t.Errorf("versión histórica conservada pese a maxVersions=0: %v", err)
	}
	assertReloadedBeta(t, s2.root, iosID, 2, 3, "notas beta", wantIOS)
}

func TestCategory(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	app := srv.URL + "/api/apps/com.example.demo-phone"
	if res := do(t, "PATCH", app, "", strings.NewReader(`{"category":"Juegos"}`), "application/json"); res.StatusCode != 401 {
		t.Errorf("patch no token: %d", res.StatusCode)
	}
	if res := do(t, "PATCH", app, testToken, strings.NewReader(`{"category":"  Juegos "}`), "application/json"); res.StatusCode != 200 {
		t.Fatalf("patch: %d", res.StatusCode)
	}
	if c := listApps(t, srv, "")[0]["category"]; c != "Juegos" {
		t.Errorf("category = %v", c)
	}
	upload(t, srv, testToken, "phone-v2.apk") // se conserva en nuevas subidas
	if c := listApps(t, srv, "")[0]["category"]; c != "Juegos" {
		t.Errorf("after upload category = %v", c)
	}
	do(t, "PATCH", app, testToken, strings.NewReader(`{"category":"`+strings.Repeat("ñ", 60)+`"}`), "application/json")
	if c := listApps(t, srv, "")[0]["category"].(string); len([]rune(c)) != 40 {
		t.Errorf("category not capped: %d", len([]rune(c)))
	}
	do(t, "PATCH", app, testToken, strings.NewReader(`{"category":""}`), "application/json")
	if c := listApps(t, srv, "")[0]["category"]; c != "" {
		t.Errorf("category not cleared: %v", c)
	}
}

func TestDeleteVersion(t *testing.T) {
	srv, s := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	upload(t, srv, testToken, "phone-v2.apk")
	u := srv.URL + "/api/apps/com.example.demo-phone/versions/"
	if res := do(t, "DELETE", u+"1", "", nil, ""); res.StatusCode != 401 {
		t.Errorf("no token: %d", res.StatusCode)
	}
	for _, c := range []string{"9", "x", "2"} {
		if res := do(t, "DELETE", u+c, testToken, nil, ""); res.StatusCode != 404 {
			t.Errorf("%s: %d", c, res.StatusCode)
		}
	}
	if res := do(t, "DELETE", u+"1", testToken, nil, ""); res.StatusCode != 204 {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	if a, _ := s.Get("com.example.demo-phone"); len(a.Versions) != 0 {
		t.Errorf("versions = %v", a.Versions)
	}
	if _, err := os.Stat(filepath.Join(s.apps, "com.example.demo-phone", "versions", "1.apk")); err == nil {
		t.Error("apk kept")
	}
	if res := do(t, "DELETE", u+"1", testToken, nil, ""); res.StatusCode != 404 {
		t.Errorf("twice: %d", res.StatusCode)
	}
}

func TestDevicesAndStats(t *testing.T) {
	srv, s := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	get := func(device string) {
		req, _ := http.NewRequest("GET", srv.URL+"/api/apps", nil)
		if device != "" {
			req.Header.Set("X-MyStore-Device", device)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	get("")
	get("POCO X6 · phone · 1.4")
	get("POCO X6 · phone · 1.4")
	get(strings.Repeat("d", 300))
	if res := do(t, "GET", srv.URL+"/api/stats", "", nil, ""); res.StatusCode != 401 {
		t.Errorf("stats no token: %d", res.StatusCode)
	}
	var st struct {
		Apps      int
		DiskBytes int64
		Devices   []struct {
			Device   string
			LastSeen string
		}
	}
	res := do(t, "GET", srv.URL+"/api/stats", testToken, nil, "")
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.Apps != 1 || st.DiskBytes <= 0 || len(st.Devices) != 2 {
		t.Fatalf("stats = %+v", st)
	}
	if len(st.Devices[0].Device) != 100 || st.Devices[1].Device != "POCO X6 · phone · 1.4" {
		t.Errorf("devices = %+v", st.Devices) // más nuevo primero, con tope de 100
	}
	if _, err := time.Parse(time.RFC3339, st.Devices[0].LastSeen); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.apps), "devices.json")); err != nil {
		t.Error("devices.json no escrito")
	}
	s2, _ := NewStore(filepath.Dir(s.apps)) // persiste entre reinicios
	if len(s2.Devices()) != 2 {
		t.Errorf("reloaded = %v", s2.Devices())
	}
}

func uploadBeta(t *testing.T, srv *httptest.Server, fixtureName string) *http.Response {
	t.Helper()
	return uploadWith(t, srv, testToken, fixtureName, "beta", "notas beta", "")
}

func TestBetaAPI(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	const app = "/api/apps/com.example.demo-phone"
	upload(t, srv, testToken, "phone-v1.apk")
	if res := uploadBeta(t, srv, "phone-v2.apk"); res.StatusCode != 201 {
		t.Fatalf("beta: %d %s", res.StatusCode, errorMessage(t, res))
	}
	a := listApps(t, srv, "")[0]
	b, _ := a["beta"].(map[string]any)
	if a["versionCode"] != float64(1) || b["versionCode"] != float64(2) || b["notes"] != "notas beta" || b["apkUrl"] != app+"/beta/apk" {
		t.Fatalf("app = %v", a)
	}
	res := do(t, "GET", srv.URL+app+"/beta/apk", "", nil, "")
	got, _ := io.ReadAll(res.Body)
	want, _ := os.ReadFile("testdata/phone-v2.apk")
	if res.StatusCode != 200 || !bytes.Equal(got, want) {
		t.Fatalf("beta apk: %d, %d bytes", res.StatusCode, len(got))
	}
	for _, p := range []string{"/beta", "/beta/promote"} { // sin token no se toca
		m := map[string]string{"/beta": "DELETE", "/beta/promote": "POST"}[p]
		if res := do(t, m, srv.URL+app+p, "", nil, ""); res.StatusCode != 401 {
			t.Errorf("%s %s sin token: %d", m, p, res.StatusCode)
		}
	}
	if res := do(t, "POST", srv.URL+app+"/beta/promote", testToken, nil, ""); res.StatusCode != 200 {
		t.Fatalf("promote: %d", res.StatusCode)
	}
	a = listApps(t, srv, "")[0]
	if a["versionCode"] != float64(2) || a["beta"] != nil {
		t.Fatalf("tras promote: %v", a)
	}
	if res := do(t, "DELETE", srv.URL+app+"/beta", testToken, nil, ""); res.StatusCode != 404 {
		t.Errorf("delete sin beta: %d", res.StatusCode)
	}
	if res := do(t, "GET", srv.URL+app+"/beta/apk", "", nil, ""); res.StatusCode != 404 {
		t.Errorf("beta apk sin beta: %d", res.StatusCode)
	}
}

func TestDeleteActiveBeta(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	app := srv.URL + "/api/apps/com.example.demo-phone"
	if res := upload(t, srv, testToken, "phone-v1.apk"); res.StatusCode != http.StatusCreated {
		t.Fatalf("estable: %d %s", res.StatusCode, errorMessage(t, res))
	}
	if res := uploadBeta(t, srv, "phone-v2.apk"); res.StatusCode != http.StatusCreated {
		t.Fatalf("beta: %d %s", res.StatusCode, errorMessage(t, res))
	}

	res := do(t, "DELETE", app+"/beta", testToken, nil, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("retirar beta: %d %s", res.StatusCode, errorMessage(t, res))
	}
	var a appJSON
	if err := json.NewDecoder(res.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	if a.Beta != nil || a.VersionCode != 1 || a.Notes != "notas" {
		t.Errorf("tras retirar beta: %+v", a)
	}
	if res := do(t, "GET", app+"/beta/apk", "", nil, ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("descarga beta retirada: %d", res.StatusCode)
	}
	res = do(t, "GET", app+"/apk", "", nil, "")
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/phone-v1.apk")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, want) {
		t.Errorf("descarga estable: %d, %d bytes", res.StatusCode, len(got))
	}
	apps := listApps(t, srv, "")
	if len(apps) != 1 || apps[0]["notes"] != "notas" || apps[0]["beta"] != nil {
		t.Errorf("catálogo tras retirar beta: %v", apps)
	}
}

func TestUploadBetaWithoutStable(t *testing.T) {
	srv, _ := newTestServer(t, 1<<20)
	if res := uploadBeta(t, srv, "phone-v2.apk"); res.StatusCode != http.StatusNotFound {
		t.Errorf("beta sin estable: %d", res.StatusCode)
	}
	if apps := listApps(t, srv, ""); len(apps) != 0 {
		t.Errorf("catálogo tras rechazar beta: %v", apps)
	}
}

func TestInvalidChannelAndBetaPromoteMetadata(t *testing.T) {
	t.Run("channel no valido devuelve 400", func(t *testing.T) {
		srv, _ := newTestServer(t, 1<<20)
		res := uploadWith(t, srv, testToken, "phone-v1.apk", "alpha", "notas", "")
		if res.StatusCode != http.StatusBadRequest || errorMessage(t, res) == "" {
			t.Fatalf("channel alpha: status %d", res.StatusCode)
		}
		if apps := listApps(t, srv, ""); len(apps) != 0 {
			t.Errorf("se guardó app con canal inválido: %v", apps)
		}
	})

	t.Run("promote conserva description, category y shots y mueve estable a versions[0]", func(t *testing.T) {
		srv, _ := newTestServer(t, 1<<20)
		const appPath = "/api/apps/com.example.demo-phone"
		if res := uploadWith(t, srv, testToken, "phone-v1.apk", "stable", "notas estable v1", "desc inicial"); res.StatusCode != http.StatusCreated {
			t.Fatalf("upload v1: %d %s", res.StatusCode, errorMessage(t, res))
		}
		if res := do(t, "PATCH", srv.URL+appPath, testToken, strings.NewReader(`{"description":"desc editada","category":"Utilidades"}`), "application/json"); res.StatusCode != http.StatusOK {
			t.Fatalf("patch: %d", res.StatusCode)
		}
		shot := pngBytes(8, 8)
		if res := postShot(t, srv, testToken, shot); res.StatusCode != http.StatusCreated {
			t.Fatalf("postShot: %d", res.StatusCode)
		}
		if res := uploadWith(t, srv, testToken, "phone-v2.apk", "beta", "notas beta v2", ""); res.StatusCode != http.StatusCreated {
			t.Fatalf("upload beta v2: %d %s", res.StatusCode, errorMessage(t, res))
		}

		res := do(t, "POST", srv.URL+appPath+"/beta/promote", testToken, nil, "")
		if res.StatusCode != http.StatusOK {
			t.Fatalf("promote: %d %s", res.StatusCode, errorMessage(t, res))
		}
		var promoted map[string]any
		if err := json.NewDecoder(res.Body).Decode(&promoted); err != nil {
			t.Fatal(err)
		}
		if promoted["versionCode"] != float64(2) || promoted["notes"] != "notas beta v2" || promoted["beta"] != nil {
			t.Errorf("promoted versión/beta = %v", promoted)
		}
		if promoted["description"] != "desc editada" || promoted["category"] != "Utilidades" {
			t.Errorf("promoted metadata = desc:%v cat:%v", promoted["description"], promoted["category"])
		}
		shots, _ := promoted["screenshots"].([]any)
		if len(shots) != 1 || shots[0] != appPath+"/screenshots/1" {
			t.Errorf("promoted shots = %v", promoted["screenshots"])
		}
		vs, _ := promoted["versions"].([]any)
		if len(vs) != 1 {
			t.Fatalf("promoted versions = %v", promoted["versions"])
		}
		v0 := vs[0].(map[string]any)
		if v0["versionCode"] != float64(1) || v0["notes"] != "notas estable v1" || v0["apkUrl"] != appPath+"/versions/1/apk" {
			t.Errorf("versions[0] = %v", v0)
		}

		shotRes := do(t, "GET", srv.URL+appPath+"/screenshots/1", "", nil, "")
		if got, _ := io.ReadAll(shotRes.Body); shotRes.StatusCode != http.StatusOK || !bytes.Equal(got, shot) {
			t.Errorf("screenshot tras promote: status %d len %d", shotRes.StatusCode, len(got))
		}
	})
}

func TestDownloadCount(t *testing.T) {
	srv, s := newTestServer(t, 1<<20)
	upload(t, srv, testToken, "phone-v1.apk")
	const url = "/api/apps/com.example.demo-phone/apk"
	do(t, "GET", srv.URL+url, "", nil, "")
	do(t, "GET", srv.URL+url, "", nil, "")
	do(t, "HEAD", srv.URL+url, "", nil, "") // ni HEAD ni las reanudaciones cuentan
	req, _ := http.NewRequest("GET", srv.URL+url, nil)
	req.Header.Set("Range", "bytes=10-")
	if res, err := http.DefaultClient.Do(req); err == nil {
		res.Body.Close()
	}
	if n := listApps(t, srv, "")[0]["downloads"]; n != float64(2) {
		t.Fatalf("downloads = %v", n)
	}
	s2, err := NewStore(s.root) // sobrevive a un reinicio
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := s2.Get("com.example.demo-phone"); a.Downloads != 2 {
		t.Fatalf("tras reinicio: %d", a.Downloads)
	}
	upload(t, srv, testToken, "phone-v2.apk") // una versión nueva no pone el contador a cero
	if n := listApps(t, srv, "")[0]["downloads"]; n != float64(2) {
		t.Fatalf("tras actualizar: %v", n)
	}
}

// versionName sale del manifest: comillas, espacios o no ASCII no deben romper la cabecera.
func TestAPKDisposition(t *testing.T) {
	for _, c := range []struct{ version, want string }{
		{"1.0", "dev.x-1.0.apk"},
		{`1.0 "beta"; x=y`, `dev.x-1.0 "beta"; x=y.apk`},
		{"2.0-ñ", "dev.x-2.0-ñ.apk"},
		{"1\r\nSet-Cookie: a", "dev.x-1__Set-Cookie: a.apk"},
	} {
		h := apkDisposition("dev.x", c.version, ".apk")
		typ, p, err := mime.ParseMediaType(h)
		if err != nil || typ != "attachment" || p["filename"] != c.want {
			t.Errorf("%q: %q → %q %q %v", c.version, h, typ, p["filename"], err)
		}
	}
}

func TestNotesByVersionAndChannel(t *testing.T) {
	for _, tc := range []struct {
		name, v1, beta, v2 string
	}{
		{"con notas", "estable uno", "prueba dos", "estable dos"},
		{"sin notas en beta", "estable uno", "", "estable dos"},
		{"sin notas en estable", "estable uno", "prueba dos", ""},
		{"sin notas en historial", "", "prueba dos", "estable dos"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, s := newTestServer(t, 1<<20)
			id := mustPut(t, s, "phone-v1.apk", tc.v1, "").ID
			if _, err := s.PutBeta(fixture(t, "phone-v2.apk"), tc.beta); err != nil {
				t.Fatal(err)
			}

			checkVersion := func(value any, code int, notes string) {
				t.Helper()
				v, ok := value.(map[string]any)
				if !ok || v["versionCode"] != float64(code) || v["notes"] != notes {
					t.Errorf("listado: se esperaba v%d con notas %q, recibido %v", code, notes, value)
				}
			}
			listed := func() map[string]any {
				t.Helper()
				apps := listApps(t, srv, "?type=phone")
				if len(apps) != 1 || apps[0]["id"] != id {
					t.Fatalf("listado inesperado: %v", apps)
				}
				return apps[0]
			}
			app := listed()
			checkVersion(app, 1, tc.v1)
			checkVersion(app["beta"], 2, tc.beta)
			detail, err := s.Get(id)
			if err != nil {
				t.Fatal(err)
			}
			if detail.VersionCode != 1 || detail.Notes != tc.v1 || detail.Beta == nil ||
				detail.Beta.VersionCode != 2 || detail.Beta.Notes != tc.beta {
				t.Errorf("detalle con beta: %+v, beta: %+v", detail, detail.Beta)
			}

			// Publicar la misma v2 como estable con sus propias notas.
			mustPut(t, s, "phone-v2.apk", tc.v2, "")
			app = listed()
			checkVersion(app, 2, tc.v2)
			history, ok := app["versions"].([]any)
			if !ok || len(history) != 1 || app["beta"] != nil {
				t.Fatalf("listado tras publicar v2: %v", app)
			}
			checkVersion(history[0], 1, tc.v1)
			detail, err = s.Get(id)
			if err != nil {
				t.Fatal(err)
			}
			if detail.VersionCode != 2 || detail.Notes != tc.v2 || detail.Beta != nil ||
				len(detail.Versions) != 1 || detail.Versions[0].VersionCode != 1 || detail.Versions[0].Notes != tc.v1 {
				t.Errorf("detalle tras publicar v2: %+v", detail)
			}
		})
	}
}

func TestBetaMinSDK(t *testing.T) {
	s := newTestStore(t)
	stable := mustPut(t, s, "phone-v1.apk", "estable", "")
	stable.MinSDK = 26
	dir, err := s.dir(stable.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMeta(dir, stable); err != nil {
		t.Fatal(err)
	}

	check := func(s *Store, code int64, sdk int, notes string) {
		t.Helper()
		a, err := s.Get(stable.ID)
		if err != nil {
			t.Fatal(err)
		}
		if a.VersionCode != 1 || a.MinSDK != 26 || a.Notes != "estable" || a.Beta == nil || a.Beta.VersionCode != code || a.Beta.MinSDK != sdk || a.Beta.Notes != notes {
			t.Fatalf("app = %+v, beta = %+v", a, a.Beta)
		}
		srv := httptest.NewServer(NewHandler(s, testToken, 1<<20))
		defer srv.Close()
		apps := listApps(t, srv, "")
		if len(apps) != 1 {
			t.Fatalf("catálogo = %v", apps)
		}
		app := apps[0]
		beta, ok := app["beta"].(map[string]any)
		if !ok || app["versionCode"] != float64(1) || app["minSdk"] != float64(26) || app["notes"] != "estable" || beta["versionCode"] != float64(code) || beta["notes"] != notes {
			t.Fatalf("catálogo = %v", app)
		}
		value, present := beta["minSdk"]
		if (sdk == 0 && present) || (sdk != 0 && value != float64(sdk)) {
			t.Fatalf("minSdk esperado %d (0 indica ausencia), beta = %v", sdk, beta)
		}
	}

	// Las APK de prueba comparten minSdk. Simulamos los metadatos tras el análisis.
	for _, tc := range []struct {
		code  int64
		sdk   int
		notes string
	}{
		{2, 31, "beta v2"}, {3, 33, "beta v3"},
	} {
		meta := stable.Meta
		meta.VersionCode, meta.MinSDK = tc.code, tc.sdk
		if _, err := s.putBeta(fixture(t, "phone-v2.apk"), tc.notes, meta); err != nil {
			t.Fatal(err)
		}
		check(s, tc.code, tc.sdk, tc.notes)
		s, err = NewStore(s.root)
		if err != nil {
			t.Fatal(err)
		}
		check(s, tc.code, tc.sdk, tc.notes)
	}

	// Los metadatos anteriores no incluían minSdk en la beta.
	stable.Beta = &Version{VersionCode: 2, Notes: "antigua"}
	if err := writeMeta(dir, stable); err != nil {
		t.Fatal(err)
	}
	check(s, 2, 0, "antigua")
}
