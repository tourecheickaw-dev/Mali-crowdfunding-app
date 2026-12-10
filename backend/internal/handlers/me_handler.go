package handlers

import (
	"errors"
	"log"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/tourecheickaw-dev/Mali-crowdfunding-app/internal/auth"
	"github.com/tourecheickaw-dev/Mali-crowdfunding-app/internal/service"
)

// MeHandler: the connected user's own profile.
type MeHandler struct {
	organisers *service.OrganiserService
	known      sync.Map // user IDs whose profile is known to exist (saves a DB read per request)
}

func NewMeHandler(organisers *service.OrganiserService) *MeHandler {
	return &MeHandler{organisers: organisers}
}

// EnsureProfile is a middleware placed after the token check. On the first
// request of a new user it creates the organizer profile automatically.
func (h *MeHandler) EnsureProfile() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := auth.UserID(c)
		if !ok {
			c.Next() // DEV_AUTH without token: nothing to create
			return
		}
		if _, seen := h.known.Load(id); seen {
			c.Next()
			return
		}
		if _, err := h.organisers.EnsureOrganizer(c.Request.Context(), id, auth.Phone(c)); err != nil {
			switch {
			case errors.Is(err, service.ErrPhoneNotAllowed):
				c.JSON(http.StatusForbidden, gin.H{"error": "this phone number is not supported yet"})
			case errors.Is(err, service.ErrPhoneTaken):
				c.JSON(http.StatusConflict, gin.H{"error": "this phone number is already used by another account"})
			default:
				log.Printf("ensure organizer: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"error": "server error"})
			}
			c.Abort()
			return
		}
		h.known.Store(id, struct{}{})
		c.Next()
	}
}

type myProfile struct {
	ID              string `json:"id"`
	DisplayName     string `json:"display_name"`
	Bio             string `json:"bio,omitempty"`
	ProfilePhotoURL string `json:"profile_photo_url,omitempty"`
	Country         string `json:"country"`
	Phone           string `json:"phone"`
}

// GetProfile returns the profile of the connected user.
func (h *MeHandler) GetProfile(c *gin.Context) {
	id := currentOrganizerID(c)
	if id == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	o, err := h.organisers.GetOrganizerByID(c.Request.Context(), id)
	if err != nil {
		log.Printf("get my profile: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "server error"})
		return
	}
	if o == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "profile not found"})
		return
	}
	c.JSON(http.StatusOK, myProfile{
		ID: o.ID, DisplayName: o.DisplayName, Bio: o.Bio,
		ProfilePhotoURL: o.ProfilePhotoURL, Country: o.Country, Phone: o.Phone,
	})
}

type updateProfileRequest struct {
	DisplayName string `json:"display_name" binding:"required,max=100"`
	Bio         string `json:"bio" binding:"max=500"`
}

// UpdateProfile changes the public name and bio.
func (h *MeHandler) UpdateProfile(c *gin.Context) {
	id := currentOrganizerID(c)
	if id == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid data: name (2-100 characters) is required"})
		return
	}
	o, err := h.organisers.UpdateProfile(c.Request.Context(), id, req.DisplayName, req.Bio)
	if err != nil {
		if errors.Is(err, service.ErrInvalidProfile) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid data: name (2-100 characters) is required"})
			return
		}
		log.Printf("update my profile: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to update profile"})
		return
	}
	c.JSON(http.StatusOK, myProfile{
		ID: o.ID, DisplayName: o.DisplayName, Bio: o.Bio,
		ProfilePhotoURL: o.ProfilePhotoURL, Country: o.Country, Phone: o.Phone,
	})
}
