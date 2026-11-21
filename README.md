# Geazy Backend API

Backend RESTful API untuk Geazy: Platform asisten gizi harian dan pencegahan stunting pada masa 1000 Hari Pertama Kehidupan (HPK), khususnya anak usia MPASI 6-24 bulan.

Seluruh angka gizi dan status pertumbuhan dihitung secara deterministik menggunakan rumus matematis dan standar baku Kemenkes/WHO. AI (Groq) hanya digunakan sebagai penerjemah bahasa alami catatan makan orang tua.

---

## 1. Sumber Resmi & Regulasi Otoritatif

Seluruh dataset rujukan terverifikasi dan dapat diakses publik melalui tautan resmi beserta nomor halaman rujukan:

| Standar / Regulasi | Penerbit Resmi | Penjelasan & Rujukan Halaman | Link Sumber Terverifikasi |
| :--- | :--- | :--- | :--- |
| WHO Child Growth Standards (2006) | World Health Organization (WHO) | Parameter LMS (Lambda-Mu-Sigma) dan formula restricted LMS / tail adjustment (nilai absolut Z > 3 SD) pada Halaman 301-304 Technical Report. | [WHO Standards](https://www.who.int/tools/child-growth-standards/standards) / [Technical Report WHO (Hal. 301-304)](https://www.who.int/publications/i/item/924154693X) |
| Standar Antropometri Anak | Permenkes RI No. 2 Tahun 2020 | Ambang batas Z-Score TB/U, BB/TB, BB/U, IMT/U dan klasifikasi status gizi balita pada Halaman 5-7 (Lampiran I). | [Permenkes No. 2 Tahun 2020 (JDIH BPK)](https://peraturan.bpk.go.id/Details/152505/permenkes-no-2-tahun-2020) |
| Definisi Balita 2T & Rujukan Puskesmas | Permenkes RI No. 14 Tahun 2019 | Definisi operasional balita 2T (tidak naik berat badan dua kali berturut-turut) dan kewajiban konfirmasi serta rujukan pada Halaman 47 (Indikator 11). | [Permenkes No. 14 Tahun 2019 (PDF Kemenkes)](https://keslan.kemkes.go.id/unduhan/fileunduhan_1658478391_486124.pdf) |
| PNPK Tata Laksana Stunting | Kepmenkes RI No. HK.01.07/MENKES/1928/2022 | Algoritma deteksi dini weight faltering, pemantauan kurva pertumbuhan, dan rujukan kasus 2T pada Halaman 13-14 dan Halaman 30. | [KMK No. HK.01.07/MENKES/1928/2022 (JDIH BPK)](https://peraturan.bpk.go.id/Details/280046/keputusan-menkes-no-hk0107menkes19282022) / [PDF Kepmenkes (Hal. 13-14, 30)](https://peraturan.bpk.go.id/Download/338789/Kepmenkes%20HK%2001.07-1928%20-%202022.pdf) |
| Tabel Komposisi Pangan Indonesia (TKPI) | Kementerian Kesehatan RI | Database komposisi nutrisi 5.288 item pangan per 100g bagian dapat dimakan (BDD) untuk modul G-NutriLog dan G-Menu. | [Panganku Kemenkes RI (5.288 Item Pangan)](https://www.panganku.org/id-ID/semua_nutrisi) |
| Angka Kecukupan Gizi (AKG) | Permenkes RI No. 28 Tahun 2019 | Target kebutuhan 10 zat gizi harian balita usia 6-11 bulan dan 1-3 tahun pada Halaman 6-7 (Lampiran). | [Permenkes No. 28 Tahun 2019 (JDIH BPK)](https://peraturan.bpk.go.id/Details/138621/permenkes-no-28-tahun-2019) |
| Pedoman Ukuran Rumah Tangga (URT) | Permenkes RI No. 41 Tahun 2014 | Rasio konversi takaran rumah tangga (sdm, sdt, butir, potong) ke gram terstandar pada Halaman 65-72 (Lampiran). | [Permenkes No. 41 Tahun 2014 (JDIH BPK)](https://peraturan.bpk.go.id/Details/119080/permenkes-no-41-tahun-2014) |
| Resep MPASI & Juknis PMT Pangan Lokal | Kementerian Kesehatan RI | Komposisi gizi minimal PMT lokal pada Halaman 12-14 (Juknis 2025) serta katalog resep kudapan dan makanan utama pada Halaman 15-42 (Buku Resep). | [Juknis PMT 2025 Kemenkes (Hal. 12-14)](https://kesprimkom.kemkes.go.id/assets/uploads/contents/others/2025kepdirjenkesprimkom576.pdf) / [Buku Resep MPASI Kemenkes (Hal. 15-42)](https://eprints.poltekkesadisutjipto.ac.id/id/eprint/1953/1/Share%20Buku%20Menu%20Makanan%20Lokal.pdf) |
| Standar Tekstur & Panduan MPASI | IDAI & WHO (2023) | Panduan tahapan tekstur MPASI, pantangan madu dan susu murni sebelum 12 bulan (IDAI), serta pedoman konsumsi protein hewani pada Halaman 20-25 (WHO). | [Panduan MPASI IDAI](https://www.idai.or.id/artikel/klinik/asi/pemberian-makanan-pendamping-air-susu-ibu-mpasi) / [WHO Complementary Feeding Guideline (Hal. 20-25)](https://www.who.int/publications/i/item/9789240081864) |

---

## 2. Alur Ekstraksi Dataset (Scraping & Normalisasi)

Dataset diekstraksi dan divalidasi ke dalam format JSON terstruktur di direktori `data/datasets/`:

1. **TKPI (`data/datasets/tkpi_foods.json`):**
   - Diekstraksi dari database publik Panganku Kemenkes via script `scripts/scrape_tkpi.py`.
   - Menggunakan sanitasi nama bahan, normalisasi nilai nutrisi numerik, serta pemetaan kategori pangan.
2. **WHO LMS (`data/datasets/who_lms_standards.json`):**
   - Diekstraksi dari tabel WHO Child Growth Standards (panjang/tinggi menurut umur, berat menurut umur, berat menurut panjang/tinggi).
   - Divalidasi akurasinya terhadap formula z-score dan tail adjustment menggunakan `scripts/verify_who_lms.py`.
3. **Resep MPASI Lokal (`data/datasets/mpasi_recipes.json`):**
   - Disusun dari buku petunjuk teknis Kemenkes dengan takaran gram pasti dan pemetaan bahan ke kode TKPI resmi.
4. **URT & Pantry Rumah Tangga (`data/datasets/urt_conversions.json` & `household_ingredients.json`):**
   - Dikonversi dari Lampiran Permenkes No. 41 Tahun 2014 untuk mendukung input takaran harian orang tua.

---

## 3. Fitur Inti Backend

### A. G-Growth (Evaluasi Antropometri Posyandu)
- Menghitung Z-Score WHO LMS: TB/U (stunting), BB/TB (wasting), dan BB/U (underweight).
- Menerapkan penyesuaian tail WHO (|Z| > 3 SD) untuk akurasi nilai ekstrem.
- Algoritma Deteksi Dini 2T / Weight Faltering: Menandai status warning atau rujukan jika berat badan anak tidak naik (T1/T2) atau turun selama dua penimbangan berturut-turut sesuai standar Permenkes 14/2019 dan KMK 1928/2022.

### B. G-NutriLog (Pencatatan Asupan Makan Harian)
- Penerjemah Bahasa Alami: Menggunakan Groq AI (`qwen/qwen3.8-27b`) untuk mengekstrak bahan dan takaran dari teks bebas orang tua.
- Kalkulasi Gizi Deterministik: Menghitung 10 zat gizi (Energi, Protein Total, Protein Hewani, Lemak, Karbohidrat, Zat Besi, Zinc, Kalsium, Vit A, Vit C) berbasis database TKPI.
- Evaluasi Defisit AKG: Menandai defisit zat gizi jika asupan harian di bawah 80% AKG rujukan.
- Fallback Rule-Based Parser: Tersedia parser regex lokal jika koneksi Groq offline.

### C. G-Menu (Rekomendasi MPASI Penutup Defisit Gizi)
- Pencocokan Pantry: Menghitung rasio kesesuaian bahan masakan terhadap stok bahan makanan di rumah.
- Weighted Gap Closure: Memberikan skor rekomendasi tertinggi pada resep yang paling efektif menutup defisit gizi harian anak.
- Dynamic Boost: Secara otomatis menaikkan bobot kalori dan protein hewani jika status G-Growth anak terindikasi 2T / risiko gagal tumbuh.
- Filter Keamanan Usia: Validasi keamanan bahan makanan dan kesesuaian tekstur berdasarkan usia anak.

### D. Autentikasi & Keamanan (Auth Service)
- Password Hashing: Menggunakan Argon2id terstandar RFC 9106.
- Verifikasi Email Wajib: OTP 5-digit numerik aman via `crypto/rand` dengan cooldown 60 detik di Redis.
- Proteksi Login: Akses login manual sebelum verifikasi ditolak dengan HTTP 403 (`EMAIL_NOT_VERIFIED`).
- Koeksistensi Google OAuth: Mendukung login Google dan password manual berdampingan tanpa overwrite akun.
- Redis Token Blacklist & Session Tracker: Revokasi access token instan saat logout atau ganti password, serta pelacakan sesi aktif terpusat.
- Domain Cookie Lintas Subdomain: Mendukung otentikasi antar-subdomain pada `*.bccdev.id`.

---

## 4. Dokumentasi API & Akses Lingkungan

- **Swagger UI Interaktif:** https://geazy-api.bccdev.id/swagger/index.html
- **API Base URL:** https://geazy-api.bccdev.id/api/v1
- **Health Check:** https://geazy-api.bccdev.id/health
- **Frontend App:** https://geazy.bccdev.id

---

## 5. Cara Menjalankan Secara Lokal

### Prasyarat:
- Go 1.22+
- PostgreSQL 15+
- Redis 7+

### Langkah Menjalankan:
```bash
# 1. Salin environment
cp .env.example .env

# 2. Jalankan database dan redis via docker-compose
docker compose up -d postgres redis mailpit

# 3. Jalankan server backend
go run cmd/api/main.go
```
