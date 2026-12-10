package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	app "lunyu/internal/app/catalog"
	"lunyu/internal/domain/catalog"
)

type sagesResponse struct {
	Total int       `json:"total"`
	Items []sageDTO `json:"items"`
}

type sageDTO struct {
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
}

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (s *Server) listSages(w http.ResponseWriter, r *http.Request) {
	directory, err := s.lister.Execute(r.Context())
	if err != nil {
		s.writeDirectoryError(w, r, err)
		return
	}
	items := make([]sageDTO, 0, len(directory.Items))
	for _, sage := range directory.Items {
		items = append(items, toSageDTO(sage))
	}
	writeJSON(w, http.StatusOK, sagesResponse{Total: len(items), Items: items})
}

func (s *Server) writeDirectoryError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	body := errorResponse{Code: "INTERNAL_ERROR", Message: "服务暂时不可用，请稍后重试"}
	if errors.Is(err, app.ErrUnavailable) {
		status = http.StatusServiceUnavailable
		body = errorResponse{Code: "SERVICE_UNAVAILABLE", Message: "智者目录暂时取不到，请稍后重试"}
	}
	s.logger.ErrorContext(r.Context(), "list sages failed",
		"request_id", requestIDFrom(r.Context()),
		"code", body.Code,
		"error", err,
	)
	writeJSON(w, status, body)
}

func toSageDTO(sage catalog.Sage) sageDTO {
	questions := sage.Questions
	if questions == nil {
		questions = []string{}
	}
	return sageDTO{
		ID:            sage.ID,
		Name:          sage.Name,
		Title:         sage.Title,
		SeaGroup:      sage.SeaGroup,
		CharacterType: sage.CharacterType,
		LifeLabel:     sage.LifeLabel,
		PortraitURL:   sage.PortraitURL,
		Welcome:       sage.Welcome,
		Questions:     questions,
		Status:        string(sage.Status),
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("encode response", "error", err)
	}
}
