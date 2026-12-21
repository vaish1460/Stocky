package handlers

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"io"
	"net/http"
	"stocky/models"
	"stocky/services"
	"strconv"
	"time"
)

type API struct {
	Service services.Service
	Log     *logrus.Logger
}

func (a API) fail(c *gin.Context, e error) {
	var p *models.Problem
	if !errors.As(e, &p) {
		a.Log.WithField("requestId", c.GetString("requestId")).WithError(e).Error("operation failed")
		p = &models.Problem{Status: 500, Code: "INTERNAL_ERROR", Message: "The operation could not be completed."}
	}
	c.AbortWithStatusJSON(p.Status, gin.H{"error": p})
}
func (a API) Router() *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		id := rand.Text()
		start := time.Now()
		c.Set("requestId", id)
		c.Header("X-Request-ID", id)
		c.Next()
		fields := logrus.Fields{"requestId": id, "httpStatus": c.Writer.Status(), "duration": time.Since(start).String(), "route": c.FullPath()}
		if id := c.GetString("rewardId"); id != "" {
			fields["rewardId"] = id
		}
		a.Log.WithFields(fields).Info("request")
	}, gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) { a.fail(c, errors.New("handler panic")) }))
	r.NoRoute(func(c *gin.Context) {
		a.fail(c, &models.Problem{Status: 404, Code: "NOT_FOUND", Message: "Unknown endpoint."})
	})
	r.GET("/health", func(c *gin.Context) {
		if e := a.Service.Store.DB.PingContext(c.Request.Context()); e != nil {
			a.fail(c, &models.Problem{Status: 503, Code: "UNAVAILABLE", Message: "Database unavailable."})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	r.POST("/reward", a.reward)
	for _, kind := range []string{"today-stocks", "historical-inr", "stats", "portfolio"} {
		r.GET("/"+kind+"/:userId", func(c *gin.Context) {
			user, e := strconv.ParseInt(c.Param("userId"), 10, 64)
			if e != nil || user <= 0 {
				a.fail(c, models.Invalid("INVALID_USER", "Supply a positive integer user ID."))
				return
			}
			data, e := a.Service.Report(c.Request.Context(), kind, user)
			if e != nil {
				a.fail(c, e)
				return
			}
			c.JSON(200, data)
		})
	}
	return r
}
func (a API) reward(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var r models.Request
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(&r); e != nil || decoder.Decode(new(any)) != io.EOF {
		a.fail(c, models.Invalid("INVALID_REQUEST", "Expected JSON with a string quantity and an RFC3339 rewardedAt."))
		return
	}
	saved, replay, e := a.Service.Allocate(c.Request.Context(), c.GetHeader("Idempotency-Key"), r)
	if e != nil {
		a.fail(c, e)
		return
	}
	c.Set("rewardId", saved.ID)
	status := 201
	if replay {
		status = 200
	}
	c.JSON(status, saved)
}
