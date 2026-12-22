package handler

import (
	"errors"
	"log"
	"strings"
	"time"

	"bj/internal/config"
	"bj/internal/constants"
	"bj/internal/domain/user/dto"
	"bj/internal/domain/user/usecase"
	"bj/internal/utils"
	"bj/middleware"

	"github.com/gofiber/fiber/v2"
)

type AdminHandler struct {
	adminUsecase usecase.AdminUsecase
}

func NewAdminHandler(usecase usecase.AdminUsecase) *AdminHandler {
	return &AdminHandler{usecase}
}

func setAuthCookie(c *fiber.Ctx, token string, remember bool) {
	ttl := time.Duration(config.JWTTTLHours()) * time.Hour
	cookie := &fiber.Cookie{
		Name:     config.AuthCookieName(),
		Value:    token,
		Path:     "/",
		HTTPOnly: true,
		Secure:   config.AuthCookieSecure(),
		SameSite: fiber.CookieSameSiteLaxMode,
	}
	if remember {
		cookie.Expires = time.Now().Add(ttl)
		cookie.MaxAge = int(ttl.Seconds())
	}
	c.Cookie(cookie)
}

func clearAuthCookie(c *fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name:     config.AuthCookieName(),
		Value:    "",
		Path:     "/",
		HTTPOnly: true,
		Secure:   config.AuthCookieSecure(),
		SameSite: fiber.CookieSameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

// Login godoc
// @Summary Admin Login
// @Description Authenticate admin. Token JWT disimpan di cookie HttpOnly (tidak dikembalikan di body).
// @Tags admins
// @Accept json
// @Produce json
// @Param request body dto.LoginRequest true "Login Credentials"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 401 {object} map[string]interface{}
// @Router /api/v1/admins/login [post]
func (h *AdminHandler) Login(c *fiber.Ctx) error {
	var req dto.LoginRequest

	// Parsing JSON Body
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": constants.MsgInvalidRequest,
		})
	}

	// Validasi Input Otomatis menggunakan Struct Validator
	if validationErrors := utils.ValidateStruct(req); validationErrors != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": constants.MsgInvalidRequest,
			"errors":  validationErrors,
		})
	}

	// Panggil Usecase Login
	resp, err := h.adminUsecase.Login(req)
	if err != nil {
		if errors.Is(err, usecase.ErrInvalidCredentials) || errors.Is(err, usecase.ErrAccountInactive) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"status":  constants.StatusError,
				"message": err.Error(),
			})
		}

		log.Printf("[AUTH] Login gagal: %v\n", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": constants.MsgInternalError,
		})
	}

	// Simpan JWT di cookie HttpOnly; body response tidak memuat token.
	setAuthCookie(c, resp.Token, req.Remember)

	// Response Sukses
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"status":  constants.StatusSuccess,
		"message": constants.MsgLoginSuccess,
		"data":    resp,
	})
}

// Register godoc
// @Summary Register New Admin
// @Description Create a new admin account (admin only)
// @Tags admins
// @Accept json
// @Produce json
// @Param request body dto.RegisterRequest true "Register Data"
// @Success 201 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /api/v1/admins/register [post]
func (h *AdminHandler) Register(c *fiber.Ctx) error {
	var req dto.RegisterRequest

	// Parsing JSON Body
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": constants.MsgInvalidRequest,
		})
	}

	// Validasi Input Otomatis menggunakan Struct Validator
	if validationErrors := utils.ValidateStruct(req); validationErrors != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": constants.MsgInvalidRequest,
			"errors":  validationErrors,
		})
	}

	// Panggil Usecase
	err := h.adminUsecase.Register(req)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "sudah terdaftar") {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"status":  constants.StatusError,
				"message": err.Error(),
			})
		}
		log.Printf("[AUTH] Register admin gagal: %v\n", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"status":  constants.StatusError,
			"message": constants.MsgInternalError,
		})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"status":  constants.StatusSuccess,
		"message": "Admin berhasil didaftarkan",
	})
}

// Logout godoc
// @Summary Admin Logout
// @Description Logout admin dengan menghapus cookie sesi
// @Tags admins
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/v1/admins/logout [post]
func (h *AdminHandler) Logout(c *fiber.Ctx) error {
	// Revoke token yang sedang dipakai (cookie atau header Bearer) agar tidak
	// bisa digunakan lagi meskipun sudah tersalin sebelum logout.
	tokenString := strings.TrimSpace(c.Cookies(config.AuthCookieName()))
	if tokenString == "" {
		if authHeader := c.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
			tokenString = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		}
	}
	middleware.RevokeToken(tokenString)

	clearAuthCookie(c)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"status":  constants.StatusSuccess,
		"message": "Berhasil logout",
	})
}
