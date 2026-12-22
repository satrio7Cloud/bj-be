package dto

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
	// Remember=true membuat cookie sesi bertahan (persistent cookie);
	// false membuat cookie hilang saat browser ditutup.
	Remember bool `json:"remember"`
}

type RegisterRequest struct {
	Fullname    string `json:"fullname" validate:"required"`
	Email       string `json:"email" validate:"required,email"`
	Password    string `json:"password" validate:"required,min=8"`
	PhoneNumber string `json:"phone_number" validate:"required"`
}

type LoginResponse struct {
	// Token tidak pernah dikirim di body JSON; hanya dipakai server untuk Set-Cookie.
	Token string    `json:"-"`
	User  AdminData `json:"user"`
}

// AdminData digunakan agar password dan data sensitif lain tidak ikut terkirim ke frontend
type AdminData struct {
	ID       string `json:"id"`
	Fullname string `json:"fullname"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}
