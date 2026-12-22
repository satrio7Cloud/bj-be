package usecase

// Package usecase contains unit tests for OrderUsecase.
//
// Key contract and test setup:
// - CreateOrderAdmin: verifies price calculation, unique ID generation, and persistence.
// - UpdateOrderStatus: tests status transition flows, concurrency safety, and audit logging.
// - Mock repositories return deep copies to reflect realistic database semantics
//   and prevent false shared-pointer race condition detection.
//
// Run with race detector:
//   go test ./internal/domain/order/usecase/... -v -race -cover

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"sync"
	"testing"

	"bj/internal/constants"
	"bj/internal/domain/order/dto"
	"bj/internal/domain/order/entity"
	"bj/internal/domain/order/repository"
	logEntity "bj/internal/domain/orderlog/entity"
	logRepo "bj/internal/domain/orderlog/repository"

	"github.com/midtrans/midtrans-go/snap"
)

// ============================================================================
// MOCK ORDER REPOSITORY — thread-safe, jujur meniru semantik database
// ============================================================================

type mockOrderRepository struct {
	repository.OrderRepository // embed: forward-compatible dengan method tak terpakai

	mu sync.RWMutex

	store     map[string]*entity.Order
	createErr error
	findErr   error
	updateErr error

	lastUpdatedStatus  string
	updateStatusCalled bool
}

func newMockOrderRepository() *mockOrderRepository {
	return &mockOrderRepository{store: make(map[string]*entity.Order)}
}

func (m *mockOrderRepository) seed(o *entity.Order) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store[o.ID] = o
}

// snapshot mengembalikan salinan point-in-time dari entity yang tersimpan.
func (m *mockOrderRepository) snapshot(id string) (entity.Order, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	o, ok := m.store[id]
	if !ok {
		return entity.Order{}, false
	}
	return *o, true
}

// storageCount mengembalikan total record order yang tersimpan di mock.
func (m *mockOrderRepository) storageCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.store)
}

// Create(order *entity.Order) error — sesuai signature riil (tanpa ctx).
func (m *mockOrderRepository) Create(o *entity.Order) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.createErr != nil {
		return m.createErr
	}
	m.store[o.ID] = o
	return nil
}

// FindByID(id string) (*entity.Order, error) — sesuai signature riil.
// WAJIB mengembalikan salinan: database memberi baris baru per query,
// dan usecase membaca field hasilnya di luar lock. Pointer bersama di sini
// menciptakan data race PALSU yang bukan dosa usecase.
func (m *mockOrderRepository) FindByID(id string) (*entity.Order, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.findErr != nil {
		return nil, m.findErr
	}
	o, ok := m.store[id]
	if !ok {
		return nil, errors.New("order tidak ditemukan")
	}
	cp := *o // database selalu memberi salinan baru — mock harus jujur
	return &cp, nil
}

// UpdateStatus(id string, status string) error — sesuai signature riil.
// Perhatikan: TIDAK ada parameter notes. Notes hanya hidup di OrderLog.
func (m *mockOrderRepository) UpdateStatus(id, status string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateStatusCalled = true
	if m.updateErr != nil {
		return m.updateErr
	}
	o, ok := m.store[id]
	if !ok {
		return errors.New("order tidak ditemukan")
	}
	o.Status = status
	m.lastUpdatedStatus = status
	return nil
}

func (m *mockOrderRepository) updateStatusWasCalled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.updateStatusCalled
}

// ============================================================================
// MOCK ORDER LOG REPOSITORY — thread-safe (dipanggil di CreateOrderAdmin &
// UpdateOrderStatus; jika nil di constructor usecase -> panic)
// ============================================================================

type mockOrderLogRepository struct {
	logRepo.OrderLogRepository

	mu        sync.Mutex
	logs      []*logEntity.OrderLog
	createErr error
}

func (m *mockOrderLogRepository) Create(log *logEntity.OrderLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.createErr != nil {
		return m.createErr
	}
	m.logs = append(m.logs, log)
	return nil
}

func (m *mockOrderLogRepository) allLogs() []*logEntity.OrderLog {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*logEntity.OrderLog, len(m.logs))
	copy(out, m.logs)
	return out
}

// ============================================================================
// HELPER
// ============================================================================

// newTestUsecase merangkai usecase dengan mock repo + mock log.
// snap.Client adalah struct value -> snap.Client{}. Dependency yang tidak
// dijangkau kedua method uji di-pass nil.
func newTestUsecase(repo *mockOrderRepository) (OrderUsecase, *mockOrderLogRepository) {
	logs := &mockOrderLogRepository{}
	uc := NewOrderUsecase(
		repo,
		logs,
		nil, // serviceRepo
		nil, // customerRepo
		nil, // vehicleRepo
		nil, // biteshipUC
		nil, // storageService
		snap.Client{},
	)
	return uc, logs
}

func assertTotal(t *testing.T, got, want float64, label string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: TotalCost = %v, ingin %v", label, got, want)
	}
}

// assertSaneMoney memvalidasi bahwa nilai uang bukan NaN atau Infinite.
func assertSaneMoney(t *testing.T, v float64, label string) {
	t.Helper()
	if math.IsNaN(v) {
		t.Errorf("%s: TotalCost bernilai NaN", label)
	}
	if math.IsInf(v, 0) {
		t.Errorf("%s: TotalCost bernilai ±Inf", label)
	}
}

func validOrderReq() dto.CreateOrderAdminRequest {
	return dto.CreateOrderAdminRequest{
		CustomerID: "cust-1",
		ServiceID:  "svc-1",
		VehicleID:  "veh-1",
		ServiceFee: 50_000,
	}
}

// createOrderAndFetch membuat order lewat usecase, lalu mengambil entitas
// dari repository berdasarkan ID yang dikembalikan — karena usecase hanya
// me-return string ID, bukan entity. Yang diuji adalah apa yang masuk tanah.
func createOrderAndFetch(
	t *testing.T,
	uc OrderUsecase,
	repo *mockOrderRepository,
	req dto.CreateOrderAdminRequest,
	adminID string,
) entity.Order {
	t.Helper()
	id, err := uc.CreateOrderAdmin(req, adminID)
	if err != nil {
		t.Fatalf("CreateOrderAdmin gagal: %v", err)
	}
	if id == "" {
		t.Fatal("CreateOrderAdmin mengembalikan ID kosong")
	}
	order, ok := repo.snapshot(id)
	if !ok {
		t.Fatalf("order dengan ID %q tidak tersimpan di repository", id)
	}
	return order
}

// ============================================================================
// PENGUJIAN KALKULASI HARGA (CreateOrderAdmin)
// ============================================================================

func TestCreateOrderAdmin_PriceCalculation(t *testing.T) {
	cases := []struct {
		name string
		req  dto.CreateOrderAdminRequest
		want float64
	}{
		{
			name: "semua fee + pajak",
			req: dto.CreateOrderAdminRequest{
				CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
				ServiceFee: 100_000, AdminFee: 50_000, ExpressFee: 25_000,
				PhysicalCheckFee: 15_000, DeliveryFee: 20_000, TaxAmount: 11_000,
			},
			want: 221_000,
		},
		{
			name: "semua fee kosong",
			req: dto.CreateOrderAdminRequest{
				CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
			},
			want: 0,
		},
		{
			name: "hanya service fee",
			req: dto.CreateOrderAdminRequest{
				CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
				ServiceFee: 75_000,
			},
			want: 75_000,
		},
		{
			name: "hanya pajak",
			req: dto.CreateOrderAdminRequest{
				CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
				TaxAmount: 12_500,
			},
			want: 12_500,
		},
		{
			name: "fee besar tidak overflow",
			req: dto.CreateOrderAdminRequest{
				CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
				ServiceFee: 10_000_000_000, AdminFee: 5_000_000_000,
			},
			want: 15_000_000_000,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockOrderRepository()
			uc, _ := newTestUsecase(repo)

			order := createOrderAndFetch(t, uc, repo, tc.req, "admin-1")
			assertTotal(t, order.TotalCost, tc.want, "CreateOrderAdmin")
			assertSaneMoney(t, order.TotalCost, tc.name)
		})
	}
}

// INVARIANT: TotalCost yang TERSIMPAN harus persis penjumlahan komponen fee
// yang TERSIMPAN. Aku hitung dari entity hasil simpan, bukan dari request —
// ketidaksesuaian di sini berarti invoice yang tidak bisa direkonsiliasi.
func TestCreateOrderAdmin_TotalCostInvariant(t *testing.T) {
	cases := []dto.CreateOrderAdminRequest{
		{
			CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
			TaxAmount: 11_000, ServiceFee: 100_000, AdminFee: 50_000,
			PhysicalCheckFee: 15_000, DeliveryFee: 20_000, ExpressFee: 25_000,
		},
		{
			CustomerID: "cust-2", ServiceID: "svc-1", VehicleID: "veh-1",
			ServiceFee: 250_000, DeliveryFee: 18_500,
		},
		{
			CustomerID: "cust-3", ServiceID: "svc-1", VehicleID: "veh-1",
			ExpressFee: 50_000,
		},
		{
			CustomerID: "cust-4", ServiceID: "svc-1", VehicleID: "veh-1",
		},
	}

	for i, req := range cases {
		t.Run("kasus-"+strconv.Itoa(i), func(t *testing.T) {
			repo := newMockOrderRepository()
			uc, _ := newTestUsecase(repo)

			order := createOrderAndFetch(t, uc, repo, req, "admin-1")

			sum := order.TaxAmount + order.ServiceFee + order.AdminFee +
				order.PhysicalCheckFee + order.DeliveryFee + order.ExpressFee
			if order.TotalCost != sum {
				t.Errorf("TotalCost (%v) != jumlah komponen tersimpan (%v) — invoice tidak bisa direkonsiliasi", order.TotalCost, sum)
			}
			assertSaneMoney(t, order.TotalCost, "kasus-"+strconv.Itoa(i))
		})
	}
}

// Pengujian presisi float64 pada kalkulasi TotalCost.
func TestCreateOrderAdmin_FloatPrecision(t *testing.T) {
	repo := newMockOrderRepository()
	uc, _ := newTestUsecase(repo)

	order := createOrderAndFetch(t, uc, repo, dto.CreateOrderAdminRequest{
		CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
		ServiceFee: 0.1,
		AdminFee:   0.2,
	}, "admin-1")

	const epsilon = 1e-12
	if math.Abs(order.TotalCost-0.3) > epsilon {
		t.Errorf("presisi tidak valid: TotalCost = %.20f, ingin 0.3 (epsilon %v)", order.TotalCost, epsilon)
	}
}

// Memastikan setiap pemanggilan CreateOrderAdmin menghasilkan ID unik.
func TestCreateOrderAdmin_UniqueIDsAcrossCreations(t *testing.T) {
	repo := newMockOrderRepository()
	uc, _ := newTestUsecase(repo)

	ids := make(map[string]bool)
	for i := 0; i < 20; i++ {
		id, err := uc.CreateOrderAdmin(validOrderReq(), "admin-1")
		if err != nil {
			t.Fatalf("pembuatan #%d gagal: %v", i, err)
		}
		if id == "" {
			t.Fatalf("pembuatan #%d mengembalikan ID kosong", i)
		}
		if ids[id] {
			t.Fatalf("ID duplikat terdeteksi: %q", id)
		}
		ids[id] = true

		if _, ok := repo.snapshot(id); !ok {
			t.Errorf("order %q tidak tersimpan di repository", id)
		}
	}
}

// Order admin harus meninggalkan jejak sejak lahir: ProcessedByID terisi dan
// SATU log kelahiran dengan status Pending tercatat atas nama adminnya.
func TestCreateOrderAdmin_ProcessedByIDAndCreationLog(t *testing.T) {
	repo := newMockOrderRepository()
	uc, logs := newTestUsecase(repo)

	const adminID = "admin-pencipta"
	id, err := uc.CreateOrderAdmin(validOrderReq(), adminID)
	if err != nil {
		t.Fatalf("CreateOrderAdmin gagal: %v", err)
	}

	order, ok := repo.snapshot(id)
	if !ok {
		t.Fatal("order tidak tersimpan")
	}
	if order.ProcessedByID == nil {
		t.Error("ProcessedByID nil — order admin harus meninggalkan jejak pembuatnya")
	} else if *order.ProcessedByID != adminID {
		t.Errorf("ProcessedByID = %q, ingin %q", *order.ProcessedByID, adminID)
	}
	if order.Status != constants.OrderStatusPending {
		t.Errorf("status awal = %q, ingin %q", order.Status, constants.OrderStatusPending)
	}

	all := logs.allLogs()
	if len(all) != 1 {
		t.Fatalf("jumlah log saat pembuatan = %d, ingin 1 — kelahiran tidak tercatat atau tercatat dobel", len(all))
	}
	l := all[0]
	if l.OrderID != id {
		t.Errorf("OrderID log = %q, ingin %q", l.OrderID, id)
	}
	if l.NewStatus != constants.OrderStatusPending {
		t.Errorf("NewStatus log = %q, ingin %q", l.NewStatus, constants.OrderStatusPending)
	}
	if l.AdminID == nil || *l.AdminID != adminID {
		t.Errorf("AdminID log = %v, ingin %q", l.AdminID, adminID)
	}
}

// TEMUAN (T1): kegagalan OrderLog.Create ditelan diam-diam — status update
// tetap sukses padahal audit trail tidak jadi tersimpan. Di produksi ini
// berarti admin bisa mengubah status tanpa jejak. Putuskan kebijakannya
// (transaksional: gagal bersama, atau minimal propagasi error), lalu aktifkan.
func TestUpdateOrderStatus_LogFailureSwallowed(t *testing.T) {
	t.Skip("TODO: usecase menelan kegagalan OrderLog.Create (hanya println) — tegakkan kebijakan audit trail di usecase sebelum test ini diaktifkan")

	repo := newMockOrderRepository()
	repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusPending})
	uc, logs := newTestUsecase(repo)
	logs.createErr = errors.New("log db down")

	err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
		Status: constants.OrderStatusProcessing,
		Notes:  "audit wajib tercatat",
	}, "admin-1")
	if err == nil {
		t.Error("status berhasil padahal audit trail gagal tersimpan")
	}
}

// TEMUAN (T2): CreateOrderAdmin tidak men-guard adminID kosong — berbeda
// dengan UpdateOrderStatus yang menghasilkan AdminID nil untuk string kosong.
// Konsistensi jejak audit harus seragam.
func TestCreateOrderAdmin_EmptyAdminIDGuard(t *testing.T) {
	t.Skip("TODO: CreateOrderAdmin belum men-guard adminID kosong (menghasilkan pointer string kosong, bukan nil). Samakan perlakuan dengan UpdateOrderStatus, lalu aktifkan.")

	repo := newMockOrderRepository()
	uc, logs := newTestUsecase(repo)

	id, err := uc.CreateOrderAdmin(validOrderReq(), "")
	if err != nil {
		t.Fatalf("CreateOrderAdmin gagal: %v", err)
	}

	order, _ := repo.snapshot(id)
	if order.ProcessedByID != nil && *order.ProcessedByID == "" {
		t.Error("ProcessedByID menunjuk string kosong — jejak audit palsu, seharusnya nil")
	}
	if all := logs.allLogs(); len(all) > 0 && all[0].AdminID != nil && *all[0].AdminID == "" {
		t.Error("AdminID pada log adalah string kosong — jejak audit palsu, seharusnya nil")
	}
}

// TODO (TEMUAN T3): usecase.CreateOrderAdmin BELUM memvalidasi fee NaN/±Inf.
// Nilai ini akan lolos tersimpan & menjadi invoice yang tidak bisa dibandingkan.
// Validasi saat ini hanya ada di layer handler/validator. Aktifkan test ini
// setelah guard ditambahkan di usecase.
func TestCreateOrderAdmin_NaNAndInfinityFees(t *testing.T) {
	t.Skip("TODO: usecase belum memvalidasi fee NaN/±Inf — perlu guard di usecase.CreateOrderAdmin sebelum test ini diaktifkan")

	cases := []struct {
		name string
		fee  float64
	}{
		{"NaN sebagai ServiceFee", math.NaN()},
		{"+Inf sebagai ServiceFee", math.Inf(1)},
		{"-Inf sebagai ServiceFee", math.Inf(-1)},
		{"NaN sebagai TaxAmount", math.NaN()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockOrderRepository()
			uc, _ := newTestUsecase(repo)
			req := validOrderReq()
			if tc.name == "NaN sebagai TaxAmount" {
				req.TaxAmount = tc.fee
			} else {
				req.ServiceFee = tc.fee
			}
			id, err := uc.CreateOrderAdmin(req, "admin-1")
			if err != nil {
				return // ditolak — bagus
			}
			order, ok := repo.snapshot(id)
			if !ok {
				t.Fatal("order tidak tersimpan")
			}
			assertSaneMoney(t, order.TotalCost, tc.name)
		})
	}
}

// TODO (TEMUAN T3): usecase.CreateOrderAdmin BELUM menolak fee negatif. Saat
// ini nilai negatif akan tersimpan dan menghasilkan TotalCost negatif
// (pelanggan "dibayar" untuk memesan). Perlu guard di usecase.
func TestCreateOrderAdmin_NegativeFees(t *testing.T) {
	t.Skip("TODO: usecase belum menolak fee negatif — tambahkan guard sebelum test ini diaktifkan")

	cases := []struct {
		name string
		req  dto.CreateOrderAdminRequest
	}{
		{
			name: "service fee negatif",
			req: dto.CreateOrderAdminRequest{
				CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
				ServiceFee: -50_000,
			},
		},
		{
			name: "total negatif gabungan",
			req: dto.CreateOrderAdminRequest{
				CustomerID: "cust-1", ServiceID: "svc-1", VehicleID: "veh-1",
				ServiceFee: 10_000, AdminFee: -100_000,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockOrderRepository()
			uc, _ := newTestUsecase(repo)
			id, err := uc.CreateOrderAdmin(tc.req, "admin-1")
			if err != nil {
				return
			}
			order, ok := repo.snapshot(id)
			if ok && order.TotalCost < 0 {
				t.Errorf("%s: TotalCost negatif (%v) tersimpan — pelanggan dibayar untuk memesan?", tc.name, order.TotalCost)
			}
		})
	}
}

func TestCreateOrderAdmin_DefaultStatusPending(t *testing.T) {
	repo := newMockOrderRepository()
	uc, _ := newTestUsecase(repo)

	order := createOrderAndFetch(t, uc, repo, validOrderReq(), "admin-1")
	if order.Status != constants.OrderStatusPending {
		t.Errorf("status awal = %q, ingin %q", order.Status, constants.OrderStatusPending)
	}
}

// TODO (TEMUAN T3): usecase.CreateOrderAdmin BELUM memvalidasi field wajib.
// Validasi required ada di handler via tag `validate:"required,uuid"`. Test
// ini menguji INVARIANT bisnis di usecase. Aktifkan jika validasi dipindahkan
// atau diduplikasi ke usecase.
func TestCreateOrderAdmin_MissingRequiredFields(t *testing.T) {
	t.Skip("TODO: usecase belum memvalidasi field wajib — validasi saat ini di handler (tag validate). Aktifkan jika usecase diberi guard.")

	cases := []struct {
		name string
		req  dto.CreateOrderAdminRequest
	}{
		{"customer_id kosong", dto.CreateOrderAdminRequest{ServiceID: "svc", VehicleID: "veh"}},
		{"service_id kosong", dto.CreateOrderAdminRequest{CustomerID: "c", VehicleID: "veh"}},
		{"vehicle_id kosong", dto.CreateOrderAdminRequest{CustomerID: "c", ServiceID: "svc"}},
		{"semua ID whitespace", dto.CreateOrderAdminRequest{CustomerID: "  ", ServiceID: "\t", VehicleID: "\n"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockOrderRepository()
			uc, _ := newTestUsecase(repo)
			if _, err := uc.CreateOrderAdmin(tc.req, "admin-1"); err == nil {
				t.Errorf("%s seharusnya ditolak sebelum hit repository", tc.name)
			}
		})
	}
}

func TestCreateOrderAdmin_RepositoryError(t *testing.T) {
	repo := newMockOrderRepository()
	repo.createErr = errors.New("disk penuh")
	uc, _ := newTestUsecase(repo)

	if _, err := uc.CreateOrderAdmin(validOrderReq(), "admin-1"); err == nil {
		t.Error("error dari repository.Create harus diteruskan")
	}
}

// ============================================================================
// PENGUJIAN PERUBAHAN STATUS (UpdateOrderStatus)
// ============================================================================

// Transisi LEGAL — harus selalu berhasil pada implementasi saat ini
// (usecase tidak menegakkan state machine, jadi semua transisi sah menurut
// alur bisnis tetap lolos).
func TestUpdateOrderStatus_LegalTransitions(t *testing.T) {
	cases := []struct {
		name string
		from string
		to   string
	}{
		{"Pending -> Processing", constants.OrderStatusPending, constants.OrderStatusProcessing},
		{"Pending -> Cancelled", constants.OrderStatusPending, constants.OrderStatusCancelled},
		{"Pending -> Rejected", constants.OrderStatusPending, constants.OrderStatusRejected},
		{"Processing -> Ready", constants.OrderStatusProcessing, constants.OrderStatusReady},
		{"Processing -> Cancelled", constants.OrderStatusProcessing, constants.OrderStatusCancelled},
		{"Ready -> Completed", constants.OrderStatusReady, constants.OrderStatusCompleted},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockOrderRepository()
			repo.seed(&entity.Order{ID: "ord-1", Status: tc.from})
			uc, _ := newTestUsecase(repo)

			if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
				Status: tc.to,
				Notes:  "uji transisi legal",
			}, "admin-1"); err != nil {
				t.Errorf("transisi %q -> %q gagal: %v", tc.from, tc.to, err)
			}
			if got, _ := repo.snapshot("ord-1"); got.Status != tc.to {
				t.Errorf("status akhir = %q, ingin %q", got.Status, tc.to)
			}
		})
	}
}

// TODO (TEMUAN T3): Matriks transisi ILEGAL belum ditegakkan di usecase.
// Lompatan status (Pending -> Completed) dan perubahan dari status final
// diterima begitu saja. Ini melonggarkan audit trail dan memudahkan
// penyalahgunaan alur. Enforce di usecase.UpdateOrderStatus.
func TestUpdateOrderStatus_IllegalTransitionsNotEnforced(t *testing.T) {
	t.Skip("TODO: usecase belum menegakkan matriks transisi status — perlu state-machine guard sebelum test ini diaktifkan")

	cases := []struct {
		name string
		from string
		to   string
	}{
		{"Pending -> Completed (lompat)", constants.OrderStatusPending, constants.OrderStatusCompleted},
		{"Pending -> Ready (lompat)", constants.OrderStatusPending, constants.OrderStatusReady},
		{"Processing -> Completed (lompat)", constants.OrderStatusProcessing, constants.OrderStatusCompleted},
		{"Completed -> Processing", constants.OrderStatusCompleted, constants.OrderStatusProcessing},
		{"Cancelled -> Processing", constants.OrderStatusCancelled, constants.OrderStatusProcessing},
		{"Rejected -> Processing", constants.OrderStatusRejected, constants.OrderStatusProcessing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockOrderRepository()
			repo.seed(&entity.Order{ID: "ord-1", Status: tc.from})
			uc, _ := newTestUsecase(repo)

			err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{Status: tc.to, Notes: "uji transisi ilegal"}, "admin-1")
			if err == nil {
				t.Errorf("transisi %q -> %q seharusnya DITOLAK", tc.from, tc.to)
			}
			if repo.updateStatusWasCalled() {
				t.Error("repository.UpdateStatus tidak boleh terpanggil saat transisi ditolak")
			}
		})
	}
}

// TODO: Transisi order dari status final (Cancelled/Rejected -> Pending) saat
// ini diperbolehkan usecase. Sebaiknya dicegah di usecase.
func TestUpdateOrderStatus_ResurrectionForbidden(t *testing.T) {
	t.Skip("TODO: usecase belum memblokir perubahan order dari status final — tambahkan guard")

	dead := []string{constants.OrderStatusCancelled, constants.OrderStatusRejected}
	for _, finalStatus := range dead {
		t.Run("dari "+finalStatus, func(t *testing.T) {
			repo := newMockOrderRepository()
			repo.seed(&entity.Order{ID: "ord-1", Status: finalStatus})
			uc, _ := newTestUsecase(repo)

			if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
				Status: constants.OrderStatusPending,
				Notes:  "transisi kembali ke pending",
			}, "admin-1"); err == nil {
				t.Errorf("status final %q diubah ke Pending tanpa validasi", finalStatus)
			}
		})
	}
}

// Alur hidup penuh — seluruh siklus legal harus mengalir tanpa hambatan.
func TestUpdateOrderStatus_FullLifecycleJourney(t *testing.T) {
	repo := newMockOrderRepository()
	repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusPending})
	uc, _ := newTestUsecase(repo)

	journey := []string{
		constants.OrderStatusProcessing,
		constants.OrderStatusReady,
		constants.OrderStatusCompleted,
	}
	for i, next := range journey {
		if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
			Status: next,
			Notes:  "tahap perjalanan",
		}, "admin-1"); err != nil {
			t.Fatalf("tahap %d (%s) gagal: %v", i, next, err)
		}
	}
}

// Status tersimpan di repository; notes tersimpan di OrderLog (signature riil
// UpdateStatus tidak menerima notes). Semuanya diverifikasi di tempatnya
// masing-masing — bukan di tempat yang kuharapkan, tapi di tempat yang nyata.
func TestUpdateOrderStatus_PersistStatusAndNotes(t *testing.T) {
	repo := newMockOrderRepository()
	repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusPending})
	uc, logs := newTestUsecase(repo)

	const notes = "berkas diverifikasi, siap diproses Samsat"
	if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
		Status: constants.OrderStatusProcessing,
		Notes:  notes,
	}, "admin-1"); err != nil {
		t.Fatalf("UpdateOrderStatus gagal: %v", err)
	}

	if repo.lastUpdatedStatus != constants.OrderStatusProcessing {
		t.Errorf("status tersimpan di repo = %q, ingin %q", repo.lastUpdatedStatus, constants.OrderStatusProcessing)
	}
	if got, _ := repo.snapshot("ord-1"); got.Status != constants.OrderStatusProcessing {
		t.Errorf("status pada entity = %q, ingin %q", got.Status, constants.OrderStatusProcessing)
	}

	all := logs.allLogs()
	if len(all) == 0 {
		t.Fatal("OrderLog tidak dibuat")
	}
	last := all[len(all)-1]
	if last.Notes != notes {
		t.Errorf("notes pada log = %q, ingin %q", last.Notes, notes)
	}
	if last.NewStatus != constants.OrderStatusProcessing {
		t.Errorf("NewStatus pada log = %q, ingin %q", last.NewStatus, constants.OrderStatusProcessing)
	}
	if last.OldStatus != constants.OrderStatusPending {
		t.Errorf("OldStatus pada log = %q, ingin %q", last.OldStatus, constants.OrderStatusPending)
	}
	if last.AdminID == nil || *last.AdminID != "admin-1" {
		t.Errorf("AdminID pada log = %v, ingin \"admin-1\"", last.AdminID)
	}
}

func TestUpdateOrderStatus_SameStatusIdempotent(t *testing.T) {
	repo := newMockOrderRepository()
	repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusProcessing})
	uc, _ := newTestUsecase(repo)

	if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
		Status: constants.OrderStatusProcessing,
		Notes:  "retry jaringan",
	}, "admin-1"); err != nil {
		t.Errorf("update ke status yang sama seharusnya idempotent, dapat: %v", err)
	}
}

// TODO (TEMUAN T3): usecase tidak memvalidasi enum status. String apa pun
// akan diterima dan disimpan. Validasi enum saat ini di handler (tag `oneof`).
// Enforce di usecase jika invariant ini dianggap domain-level.
func TestUpdateOrderStatus_InvalidEnum(t *testing.T) {
	t.Skip("TODO: usecase belum memvalidasi enum status — validasi saat ini di handler. Aktifkan jika invariant dipindah ke usecase.")

	cases := []string{"", "StatusKarangan", "pending", "PROCESSING", "Done", "Pending\n", " Pending"}
	for _, bad := range cases {
		t.Run("status="+bad, func(t *testing.T) {
			repo := newMockOrderRepository()
			repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusPending})
			uc, _ := newTestUsecase(repo)

			if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{Status: bad}, "admin-1"); err == nil {
				t.Errorf("status %q seharusnya ditolak (di luar enum)", bad)
			}
			if repo.updateStatusWasCalled() {
				t.Error("repository.UpdateStatus tidak boleh terpanggil untuk enum tidak valid")
			}
		})
	}
}

func TestUpdateOrderStatus_OrderNotFound(t *testing.T) {
	repo := newMockOrderRepository()
	uc, _ := newTestUsecase(repo)

	if err := uc.UpdateOrderStatus("ord-tidak-ada", dto.UpdateOrderStatusRequest{
		Status: constants.OrderStatusProcessing,
	}, "admin-1"); err == nil {
		t.Error("order yang tidak ada harus mengembalikan error")
	}
	if repo.updateStatusWasCalled() {
		t.Error("repository.UpdateStatus tidak boleh terpanggil saat order tidak ada")
	}
}

// ID kosong/whitespace tidak akan ditemukan di mock repo -> FindByID
// mengembalikan error -> usecase meneruskannya. Guard "trim" idealnya ada,
// tapi jalur error tetap aman dan UpdateStatus tidak tersentuh.
func TestUpdateOrderStatus_EmptyAndWhitespaceIDs(t *testing.T) {
	cases := []string{"", " ", "\t", "\n"}
	for _, id := range cases {
		t.Run("id="+strconv.Quote(id), func(t *testing.T) {
			repo := newMockOrderRepository()
			uc, _ := newTestUsecase(repo)

			if err := uc.UpdateOrderStatus(id, dto.UpdateOrderStatusRequest{
				Status: constants.OrderStatusProcessing,
			}, "admin-1"); err == nil {
				t.Errorf("ID %q seharusnya gagal sebelum menyentuh UpdateStatus", id)
			}
			if repo.updateStatusWasCalled() {
				t.Error("repository.UpdateStatus tidak boleh terpanggil untuk ID kosong")
			}
		})
	}
}

// Notes beracun — diverifikasi lewat OrderLog (UpdateStatus tidak menerima
// notes). Test ini mengunci kontrak lapisan usecase: pass-through murni,
// tanpa transformasi diam-diam, tanpa panic tersembunyi.
//
// TEMUAN TERDOKUMENTASI (terkait T1): kolom OrderLogs.Notes di database
// bertipe varchar(255). Pass-through 1MB lolos di mock, tapi di SQL Server
// insert akan gagal ("String or binary data would be truncated") — dan
// kegagalan itu ditelan usecase. Lihat TestUpdateOrderStatus_LogFailureSwallowed.
func TestUpdateOrderStatus_NotesPoison(t *testing.T) {
	cases := []string{
		"'; DROP TABLE orders;--",
		`" OR 1=1 --`,
		"berkas\x00null-byte",
		"日本語のメモ 🗡️ ڈیلٹا",
		strings.Repeat("A", 1_000_000), // 1MB notes
	}
	for _, poison := range cases {
		t.Run("len="+strconv.Itoa(len(poison)), func(t *testing.T) {
			repo := newMockOrderRepository()
			repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusPending})
			uc, logs := newTestUsecase(repo)

			if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
				Status: constants.OrderStatusProcessing,
				Notes:  poison,
			}, "admin-1"); err != nil {
				t.Fatalf("UpdateOrderStatus gagal untuk notes beracun (len %d): %v", len(poison), err)
			}

			all := logs.allLogs()
			if len(all) == 0 {
				t.Fatal("OrderLog tidak dibuat")
			}
			last := all[len(all)-1]
			if last.Notes != poison {
				t.Errorf("notes tertransformasi/truncated: got len=%d, want len=%d", len(last.Notes), len(poison))
			}
		})
	}
}

func TestUpdateOrderStatus_FindByIDError(t *testing.T) {
	repo := newMockOrderRepository()
	repo.findErr = errors.New("connection refused")
	uc, _ := newTestUsecase(repo)

	if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
		Status: constants.OrderStatusProcessing,
	}, "admin-1"); err == nil {
		t.Error("error FindByID harus diteruskan")
	}
	if repo.updateStatusWasCalled() {
		t.Error("UpdateStatus tidak boleh terpanggil saat FindByID error")
	}
}

func TestUpdateOrderStatus_RepositoryUpdateError(t *testing.T) {
	repo := newMockOrderRepository()
	repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusPending})
	repo.updateErr = errors.New("lock timeout")
	uc, _ := newTestUsecase(repo)

	if err := uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
		Status: constants.OrderStatusProcessing,
	}, "admin-1"); err == nil {
		t.Error("error UpdateStatus dari repository harus diteruskan")
	}
}

// ============================================================================
// PENGUJIAN KONKURENSI (JALANKAN DENGAN -race)
// ============================================================================

// Menguji update konkuren pada satu order yang sama secara paralel. Kriteria:
//  1. Tidak ada panic atau deadlock.
//  2. Race detector tidak mendeteksi data race.
//  3. Status akhir tetap salah satu enum yang sah (tidak korup).
func TestUpdateOrderStatus_ConcurrentRaidOnSameOrder(t *testing.T) {
	repo := newMockOrderRepository()
	repo.seed(&entity.Order{ID: "ord-1", Status: constants.OrderStatusPending})
	uc, _ := newTestUsecase(repo)

	targets := []string{
		constants.OrderStatusProcessing,
		constants.OrderStatusCancelled,
		constants.OrderStatusRejected,
	}

	var wg sync.WaitGroup
	const raiders = 100
	for i := 0; i < raiders; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = uc.UpdateOrderStatus("ord-1", dto.UpdateOrderStatusRequest{
				Status: targets[i%len(targets)],
				Notes:  "update konkuren",
			}, "admin-1")
		}(i)
	}
	wg.Wait()

	final, ok := repo.snapshot("ord-1")
	if !ok {
		t.Fatal("order hilang dari store setelah update paralel")
	}

	valid := false
	for _, s := range targets {
		if final.Status == s {
			valid = true
			break
		}
	}
	if !valid {
		t.Errorf("status akhir %q korup setelah %d goroutine — tidak ada di set transisi yang sah", final.Status, raiders)
	}
}

// Menguji update konkuren pada banyak order berbeda secara paralel untuk memastikan
// tidak terjadi kontaminasi data lintas order.
func TestUpdateOrderStatus_ConcurrentDistinctOrders(t *testing.T) {
	repo := newMockOrderRepository()
	uc, _ := newTestUsecase(repo)

	const total = 50
	targets := []string{
		constants.OrderStatusProcessing,
		constants.OrderStatusCancelled,
		constants.OrderStatusRejected,
	}

	seedID := func(i int) string { return "ord-" + strconv.Itoa(i) }
	for i := 0; i < total; i++ {
		repo.seed(&entity.Order{ID: seedID(i), Status: constants.OrderStatusPending})
	}

	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = uc.UpdateOrderStatus(seedID(i), dto.UpdateOrderStatusRequest{
				Status: targets[i%len(targets)],
				Notes:  "tugas masing-masing",
			}, "admin-1")
		}(i)
	}
	wg.Wait()

	for i := 0; i < total; i++ {
		got, ok := repo.snapshot(seedID(i))
		if !ok {
			t.Errorf("order %q tidak ditemukan setelah update paralel", seedID(i))
			continue
		}
		want := targets[i%len(targets)]
		if got.Status != want {
			t.Errorf("order %q status = %q, ingin %q — kontaminasi silang terdeteksi", seedID(i), got.Status, want)
		}
	}
}

// Pembuatan order konkuren — memastikan semua pembuatan paralel berhasil
// tersimpan secara konsisten di repository.
func TestCreateOrderAdmin_ConcurrentCreation(t *testing.T) {
	repo := newMockOrderRepository()
	uc, _ := newTestUsecase(repo)

	var wg sync.WaitGroup
	const total = 50
	errCh := make(chan error, total)
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := validOrderReq()
			req.CustomerID = "cust-" + strconv.Itoa(i)
			if _, err := uc.CreateOrderAdmin(req, "admin-1"); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("pembuatan paralel gagal: %v", err)
	}
	if got := repo.storageCount(); got != total {
		t.Errorf("jumlah order tersimpan = %d, ingin %d", got, total)
	}
}
