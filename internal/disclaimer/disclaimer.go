// Package disclaimer provides the medical disclaimer shown alongside growth,
// nutrition, and menu guidance. It is intentionally kept in one place so every
// API response uses the same wording.
package disclaimer

// Medical is the standard disclaimer for Geazy outputs that interpret a
// child's growth or nutrient intake. It must not be shortened or omitted in
// user-facing responses.
const Medical = "Informasi ini merupakan pemantauan awal berbasis standar WHO dan bukan pengganti diagnosis tenaga kesehatan. Jika berisiko Kuning atau Merah, segera konsultasikan ke Posyandu atau Puskesmas."
