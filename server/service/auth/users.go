package auth

import (
	"errors"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/proto"
	"NanoKVM-Server/service/apikey"
	"NanoKVM-Server/utils"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

var errInvalidPassword = errors.New("invalid password")

func (s *Service) ListUsers(c *gin.Context) {
	var rsp proto.Response
	users, err := authn.DefaultStore.List()
	if err != nil {
		rsp.ErrRsp(c, -1, "failed to load users")
		return
	}
	settings, err := loadOIDCSettings()
	if err != nil {
		log.Warnf("oidc settings: %s", err)
	}
	result := make([]proto.UserInfo, 0, len(users))
	for _, user := range users {
		// A link under an issuer the settings no longer name is no link
		// (see authn.Store.BindOIDC), so the account is offered for linking.
		linked := user.OIDCLinked && (settings.Issuer == "" || user.OIDCIssuer == settings.Issuer)
		result = append(result, proto.UserInfo{
			Username:      user.Username,
			Role:          string(user.Role),
			Grants:        grantNames(user.Grants),
			Enabled:       user.Enabled,
			SystemAccount: user.SystemAccount,
			TOTPEnabled:   user.TOTPEnabled,
			OIDCLinked:    linked,
		})
	}
	rsp.OkRspWithData(c, &proto.ListUsersRsp{Users: result})
}

func (s *Service) CreateUser(c *gin.Context) {
	var req proto.CreateUserReq
	var rsp proto.Response
	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid parameters")
		return
	}
	password, err := decodePassword(req.Password)
	if err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}
	var grants []authn.Grant
	if req.Grants != nil {
		grants = toGrants(*req.Grants)
	}
	if err = forgetKeysOfMissing(req.Username); err != nil {
		rsp.ErrRsp(c, -3, "failed to remove the API keys of an earlier account of that name")
		return
	}
	if err = authn.DefaultStore.CreateWithGrants(req.Username, password, authn.Role(req.Role), grants); err != nil {
		rsp.ErrRsp(c, -3, err.Error())
		return
	}
	rsp.OkRsp(c)
	log.Infof("user created: %s (%s)", req.Username, req.Role)
}

func (s *Service) UpdateUser(c *gin.Context) {
	var req proto.UpdateUserReq
	var rsp proto.Response
	if err := proto.ParseFormRequest(c, &req); err != nil || (req.Role == nil && req.Enabled == nil && req.Grants == nil) {
		rsp.ErrRsp(c, -1, "invalid parameters")
		return
	}
	principal, _ := middleware.CurrentPrincipal(c)
	patch := authn.UserPatch{Enabled: req.Enabled}
	if req.Role != nil {
		role := authn.Role(*req.Role)
		patch.Role = &role
	}
	if req.Grants != nil {
		grants := toGrants(*req.Grants)
		patch.Grants = &grants
	}
	username := c.Param("username")
	if _, err := authn.DefaultStore.Update(principal.Username, username, patch); err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}
	middleware.RevokeUserSessions(username)
	rsp.OkRsp(c)
	log.Infof("user updated: %s", username)
}

// ListGrants returns the grant catalog, for the account editor.
func (s *Service) ListGrants(c *gin.Context) {
	var rsp proto.Response
	rsp.OkRspWithData(c, gin.H{"grants": authn.GrantCatalog()})
}

// toGrants never returns nil, which would mean the default grants.
func toGrants(names []string) []authn.Grant {
	grants := make([]authn.Grant, 0, len(names))
	for _, name := range names {
		grants = append(grants, authn.Grant(name))
	}
	return grants
}

func grantNames(grants []authn.Grant) []string {
	names := make([]string, 0, len(grants))
	for _, grant := range grants {
		names = append(names, string(grant))
	}
	return names
}

func (s *Service) DeleteUser(c *gin.Context) {
	var rsp proto.Response
	principal, _ := middleware.CurrentPrincipal(c)
	username := c.Param("username")
	if err := authn.DefaultStore.Delete(principal.Username, username); err != nil {
		rsp.ErrRsp(c, -1, err.Error())
		return
	}
	middleware.RevokeUserSessions(username)
	// The keys stopped working with the account. A failure here is not the
	// request's: the account is gone, and creating it again removes them.
	if err := apikey.RevokeUser(username); err != nil {
		log.Errorf("remove the API keys of %s: %s", username, err)
	}
	rsp.OkRsp(c)
	log.Infof("user deleted: %s", username)
}

// forgetKeysOfMissing removes the API keys left by an earlier account of this
// name, which the new account would otherwise take over: one deleted by a
// server that kept them, or from a shell. An account that exists keeps its
// keys.
func forgetKeysOfMissing(username string) error {
	if _, err := authn.DefaultStore.Get(username); !errors.Is(err, authn.ErrUserNotFound) {
		return err
	}
	return apikey.RevokeUser(username)
}

func (s *Service) ChangeUserPassword(c *gin.Context) {
	var req proto.ChangePasswordReq
	var rsp proto.Response
	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid parameters")
		return
	}
	username := c.Param("username")
	user, err := authn.DefaultStore.Get(username)
	if err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}
	if user.SystemAccount {
		rsp.ErrRsp(c, -3, "the device owner must change its own password")
		return
	}
	if err := changeUserPassword(username, req.Password); err != nil {
		rsp.ErrRsp(c, -4, err.Error())
		return
	}
	middleware.RevokeUserSessions(username)
	rsp.OkRsp(c)
	log.Infof("password reset for user: %s", username)
}

func decodePassword(encrypted string) (string, error) {
	password, err := utils.DecodeDecrypt(encrypted)
	if err != nil || password == "" {
		return "", errInvalidPassword
	}
	if err = authn.ValidatePassword(password); err != nil {
		return "", err
	}
	return password, nil
}
