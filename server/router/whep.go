package router

import (
	"github.com/gin-gonic/gin"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/whep"
)

// whepRouter serves the WHEP endpoint (ironkvm-dist#145) and, to an
// administrator, its switch.
func whepRouter(r *gin.Engine) {
	service := whep.New(whep.Deps{
		Enabled:    whepSetting.Get,
		SetEnabled: whepSetting.Set,
	})

	// The endpoint takes its own Bearer token and never the cookie.
	service.Register(r)

	admin := r.Group("/api").Use(
		middleware.CheckToken(),
		middleware.RequireRole(authn.RoleAdmin),
	)
	admin.GET("/stream/whep", service.GetSettings)
	admin.POST("/stream/whep", service.SetSettings)
}

// whepSetting is config's WHEP.Enabled, which the owner can change while the
// service reads it.
var whepSetting = config.NewBlock(func(c *config.Config) *bool { return &c.WHEP.Enabled })
