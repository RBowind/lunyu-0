package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	apihandler "lunyu/internal/adapter/http"
	app "lunyu/internal/app/catalog"
	"lunyu/internal/domain/catalog"
)

type fakeLister struct {
	directory app.Directory
	err       error
}

func (f *fakeLister) Execute(context.Context) (app.Directory, error) {
	return f.directory, f.err
}

type fakeReady struct{ err error }

func (f *fakeReady) Ping(context.Context) error { return f.err }

func TestHTTP(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "目录接口")
}

func newServer(lister *fakeLister, ready *fakeReady) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return apihandler.NewServer(lister, ready, logger).Handler()
}

func get(handler http.Handler, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

var _ = Describe("GET /api/v1/sages", func() {
	It("按契约返回目录与生卒串", func() {
		lister := &fakeLister{directory: app.Directory{Items: []catalog.Sage{
			{
				ID: 3, Name: "孔子", Title: "思想家 · 教育家",
				LifeLabel: "前551 — 前479", PortraitURL: "assets/portraits/sage-3.webp",
				Welcome: "仁者爱人。", Questions: []string{"问一", "问二", "问三"},
				Status: catalog.StatusOnline, SeaGroup: "human_sages", CharacterType: "human",
			},
			{
				ID: 1, Name: "苏格拉底", Title: "古希腊哲学家",
				LifeLabel: "前470 — 前399", PortraitURL: "assets/portraits/sage-1.webp",
				Welcome: "认识你自己。", Questions: []string{"问一", "问二", "问三"},
				Status: catalog.StatusOnline,
			},
		}}}

		response := get(newServer(lister, &fakeReady{}), "/api/v1/sages")

		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(response.Header().Get("Content-Type")).To(Equal("application/json; charset=utf-8"))
		var body struct {
			Total int `json:"total"`
			Items []struct {
				ID            int      `json:"id"`
				Name          string   `json:"name"`
				Title         string   `json:"title"`
				SeaGroup      string   `json:"seaGroup"`
				CharacterType string   `json:"characterType"`
				LifeLabel     string   `json:"lifeLabel"`
				PortraitURL   string   `json:"portraitUrl"`
				Welcome       string   `json:"welcome"`
				Questions     []string `json:"questions"`
				Status        string   `json:"status"`
			} `json:"items"`
		}
		Expect(json.Unmarshal(response.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Total).To(Equal(2))
		Expect(body.Items).To(HaveLen(2))
		Expect(body.Items[0].ID).To(Equal(3))
		Expect(body.Items[0].SeaGroup).To(Equal("human_sages"))
		Expect(body.Items[0].CharacterType).To(Equal("human"))
		Expect(body.Items[0].LifeLabel).To(Equal("前551 — 前479"))
		Expect(body.Items[0].PortraitURL).To(Equal("assets/portraits/sage-3.webp"))
		Expect(body.Items[0].Questions).To(HaveLen(3))
		Expect(body.Items[0].Status).To(Equal("online"))
	})

	It("目录为空时返回空数组", func() {
		response := get(newServer(&fakeLister{directory: app.Directory{}}, &fakeReady{}), "/api/v1/sages")

		Expect(response.Code).To(Equal(http.StatusOK))
		var body map[string]any
		Expect(json.Unmarshal(response.Body.Bytes(), &body)).To(Succeed())
		Expect(body["items"]).NotTo(BeNil())
		Expect(body["total"]).To(BeNumerically("==", 0))
	})

	It("回源失败时返回 503 SERVICE_UNAVAILABLE", func() {
		lister := &fakeLister{err: app.ErrUnavailable}

		response := get(newServer(lister, &fakeReady{}), "/api/v1/sages")

		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.Unmarshal(response.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Code).To(Equal("SERVICE_UNAVAILABLE"))
	})

	It("非预期错误返回 500", func() {
		lister := &fakeLister{err: errors.New("boom")}

		response := get(newServer(lister, &fakeReady{}), "/api/v1/sages")

		Expect(response.Code).To(Equal(http.StatusInternalServerError))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.Unmarshal(response.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Code).To(Equal("INTERNAL_ERROR"))
	})

	It("响应带请求标识", func() {
		response := get(newServer(&fakeLister{}, &fakeReady{}), "/api/v1/sages")

		Expect(response.Header().Get("X-Request-Id")).NotTo(BeEmpty())
	})
})

var _ = Describe("健康检查", func() {
	It("通用健康检查不查数据库并返回 ok", func() {
		response := get(newServer(&fakeLister{}, &fakeReady{err: errors.New("db down")}), "/api/health")

		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(response.Body.String()).To(Equal("{\"status\":\"ok\"}\n"))
	})

	It("平台健康检查返回 ok", func() {
		response := get(newServer(&fakeLister{}, &fakeReady{err: errors.New("db down")}), "/healthz")

		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(response.Body.String()).To(ContainSubstring(`"status":"ok"`))
	})

	It("存活检查不依赖数据库", func() {
		response := get(newServer(&fakeLister{}, &fakeReady{err: errors.New("db down")}), "/livez")

		Expect(response.Code).To(Equal(http.StatusOK))
	})

	It("就绪检查在数据库可用时返回 200", func() {
		response := get(newServer(&fakeLister{}, &fakeReady{}), "/readyz")

		Expect(response.Code).To(Equal(http.StatusOK))
	})

	It("就绪检查在数据库不可用时返回 503", func() {
		response := get(newServer(&fakeLister{}, &fakeReady{err: errors.New("db down")}), "/readyz")

		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
	})
})
