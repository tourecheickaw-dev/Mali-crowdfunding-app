package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tourecheickaw-dev/Mali-crowdfunding-app/internal/auth"
	"github.com/tourecheickaw-dev/Mali-crowdfunding-app/internal/models"
	"github.com/tourecheickaw-dev/Mali-crowdfunding-app/internal/service"
)

type PayoutAccountHandler struct {
	payoutService *service.PayoutAccountService
	notifier      service.Notifier
}

func NewPayoutAccountHandler(payoutService *service.PayoutAccountService) *PayoutAccountHandler {
	return &PayoutAccountHandler{payoutService: payoutService}
}

// SetNotifier plugs the SMS sender used for security alerts.
func (h *PayoutAccountHandler) SetNotifier(n service.Notifier) { h.notifier = n }

type addPayoutAccountRequest struct {
	Type          models.PayoutType `json:"type" binding:"required"`
	AccountName   string            `json:"account_name" binding:"required,max=100"`
	AccountNumber string            `json:"account_number" binding:"required,max=50"`
	BankName      string            `json:"bank_name" binding:"max=100"`
	BankCode      string            `json:"bank_code" binding:"max=50"`
	Country       string            `json:"country" binding:"omitempty,len=2"`
}

// Add adds a payout account to the connected organizer.
// The route requires a recent PIN (see main.go). The first account becomes
// active on its own; later ones only receive donations once chosen with
// SetActive, which sends the security alert.
func (h *PayoutAccountHandler) Add(c *gin.Context) {
	organizerID := currentOrganizerID(c)
	if organizerID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	var req addPayoutAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid data"})
		return
	}

	account, err := h.payoutService.AddPayoutAccount(c.Request.Context(), service.AddPayoutAccountInput{
		OrganizerID:   organizerID,
		Type:          req.Type,
		AccountName:   req.AccountName,
		AccountNumber: req.AccountNumber,
		BankName:      req.BankName,
		BankCode:      req.BankCode,
		Country:       strings.ToUpper(req.Country),
	})
	if err != nil {
		respondServiceError(c, err, "unable to add account")
		return
	}

	c.JSON(http.StatusCreated, account)
}

// List returns the payout accounts of the connected organizer.
func (h *PayoutAccountHandler) List(c *gin.Context) {
	organizerID := currentOrganizerID(c)
	if organizerID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	accounts, err := h.payoutService.GetOrganizerPayoutAccounts(c.Request.Context(), organizerID)
	if err != nil {
		respondServiceError(c, err, "server error")
		return
	}
	if accounts == nil {
		accounts = []models.PayoutAccount{}
	}
	c.JSON(http.StatusOK, accounts)
}

// SetActive chooses the account that receives upcoming donations.
// The route requires a recent PIN (see main.go). When the active account really
// changes, an SMS alert goes to the owner so a hijacking is noticed quickly.
func (h *PayoutAccountHandler) SetActive(c *gin.Context) {
	organizerID := currentOrganizerID(c)
	if organizerID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	ctx := c.Request.Context()
	accountID := c.Param("id")

	// Before the change: who receives the donations today, and which account is chosen?
	var previous, target *models.PayoutAccount
	if accounts, err := h.payoutService.GetOrganizerPayoutAccounts(ctx, organizerID); err == nil {
		for i := range accounts {
			if accounts[i].IsActive {
				previous = &accounts[i]
			}
			if accounts[i].ID == accountID {
				target = &accounts[i]
			}
		}
	}

	if err := h.payoutService.SetActiveAccount(ctx, organizerID, accountID); err != nil {
		respondServiceError(c, err, "unable to change active account")
		return
	}

	if previous != nil && target != nil && previous.ID != target.ID {
		h.alertActiveAccountChanged(c, previous, target)
	}

	c.JSON(http.StatusOK, gin.H{"message": "active account updated"})
}

// alertActiveAccountChanged texts the owner. Best effort: if the SMS fails, the change
// stays valid and the error is only logged. It runs BEFORE the response is sent
// because on AWS Lambda anything still running after the response may be frozen.
func (h *PayoutAccountHandler) alertActiveAccountChanged(c *gin.Context, previous, target *models.PayoutAccount) {
	if h.notifier == nil {
		return
	}

	// Recipients: the login number, and the number of the previous account (if it is
	// a phone). Duplicates are removed so nobody receives the SMS twice.
	seen := map[string]bool{}
	var recipients []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			recipients = append(recipients, p)
		}
	}
	add(auth.Phone(c))
	if previous.Type != models.PayoutBank {
		add(previous.AccountNumber)
	}
	if len(recipients) == 0 {
		return
	}

	// Plain letters only (no accents): the SMS stays in one cheap segment.
	contact := os.Getenv("SUPPORT_CONTACT")
	if contact == "" {
		contact = "demso.app"
	}
	msg := fmt.Sprintf(
		"Demso: les dons de ta cagnotte iront maintenant sur %s %s. Ce n'est pas toi ? Contacte-nous vite : %s",
		payoutLabel(target.Type), lastDigits(target.AccountNumber), contact,
	)

	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 4*time.Second)
	defer cancel()
	for _, phone := range recipients {
		if err := h.notifier.SendSMS(sendCtx, phone, msg); err != nil {
			log.Printf("security alert SMS failed: %v", err)
		}
	}
}

func payoutLabel(t models.PayoutType) string {
	switch t {
	case models.PayoutOrangeMoney:
		return "Orange Money"
	case models.PayoutWave:
		return "Wave"
	case models.PayoutMoov:
		return "Moov Money"
	case models.PayoutBank:
		return "compte bancaire"
	case models.PayoutMTN:
		return "MTN MoMo"
	case models.PayoutFreeMoney:
		return "Free Money"
	case models.PayoutWizall:
		return "Wizall"
	default:
		return "un autre compte"
	}
}

// lastDigits shows only the end of the number: "...1234".
func lastDigits(n string) string {
	n = strings.ReplaceAll(n, " ", "")
	if len(n) <= 4 {
		return "..." + n
	}
	return "..." + n[len(n)-4:]
}
