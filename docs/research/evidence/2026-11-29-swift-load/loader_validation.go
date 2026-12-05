//go:build ignore

package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	gotreesitter "github.com/odvcencio/gotreesitter"
)

func main() {
	mode := flag.String("mode", "cases", "validation mode: cases or matrix")
	blobDir := flag.String("blob-dir", "", "directory containing the embedded grammar .bin files")
	swiftBlobPath := flag.String("swift-blob", "", "path to the Swift grammar blob")
	flag.Parse()

	var err error
	switch *mode {
	case "cases":
		err = runCases(*swiftBlobPath)
	case "matrix":
		err = runMatrix(*blobDir)
	default:
		err = fmt.Errorf("unknown mode %q", *mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runMatrix(blobDir string) error {
	if blobDir == "" {
		return fmt.Errorf("-blob-dir is required in matrix mode")
	}
	paths, err := filepath.Glob(filepath.Join(blobDir, "*.bin"))
	if err != nil {
		return err
	}
	sort.Strings(paths)
	failedLoads := 0
	failedEncodes := 0
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		lang, err := gotreesitter.LoadLanguage(data)
		if err != nil {
			failedLoads++
			fmt.Printf("load-error\t%s\t%s\n", filepath.Base(path), err)
			continue
		}
		normalized, err := gotreesitter.EncodeLanguageBlob(lang)
		if err != nil {
			failedEncodes++
			fmt.Printf("encode-error\t%s\t%s\n", filepath.Base(path), err)
			continue
		}
		blobHash := sha256.Sum256(data)
		normalizedHash := sha256.Sum256(normalized)
		fmt.Printf("blob\t%s\t%s\t%s\t%d\t%d\t%x\n",
			strings.TrimSuffix(filepath.Base(path), ".bin"),
			fmt.Sprintf("%x", blobHash),
			lang.Name,
			len(data),
			len(normalized),
			normalizedHash,
		)
		lang = nil
		runtime.GC()
	}
	fmt.Fprintf(os.Stderr, "matrix-count\t%d\tload-errors=%d\tencode-errors=%d\n", len(paths), failedLoads, failedEncodes)
	if failedLoads != 0 || failedEncodes != 0 {
		return fmt.Errorf("matrix had %d load errors and %d re-encode errors", failedLoads, failedEncodes)
	}
	return nil
}

func runCases(swiftBlobPath string) error {
	if swiftBlobPath == "" {
		return fmt.Errorf("-swift-blob is required in cases mode")
	}
	swiftBlob, err := os.ReadFile(swiftBlobPath)
	if err != nil {
		return fmt.Errorf("read Swift blob: %w", err)
	}
	lang, err := gotreesitter.LoadLanguage(swiftBlob)
	if err != nil {
		return fmt.Errorf("load Swift fixture: %w", err)
	}

	trailerLanguage := *lang
	trailerEntries := uint64(32_768)
	stateCount := uint64(lang.StateCount)
	symbolCount := uint64(lang.SymbolCount)
	if stateCount == 0 || symbolCount == 0 || stateCount*symbolCount < trailerEntries {
		return fmt.Errorf("Swift grammar cannot hold %d unique LargeStateGotos entries", trailerEntries)
	}
	trailerLanguage.LargeStateGotos = make(map[uint64]gotreesitter.StateID, trailerEntries)
	for index := uint64(0); index < trailerEntries; index++ {
		state := index % stateCount
		symbol := index / stateCount
		key := state<<32 | symbol
		trailerLanguage.LargeStateGotos[key] = 0
	}
	trailerBlob, err := gotreesitter.EncodeLanguageBlob(&trailerLanguage)
	if err != nil {
		return fmt.Errorf("encode trailer fixture: %w", err)
	}
	invalidTrailerLanguage := *lang
	invalidTrailerLanguage.LargeStateGotos = map[uint64]gotreesitter.StateID{
		uint64(lang.StateCount) << 32: 0,
	}
	invalidTrailerBlob, err := gotreesitter.EncodeLanguageBlob(&invalidTrailerLanguage)
	if err != nil {
		return fmt.Errorf("encode invalid trailer fixture: %w", err)
	}

	legacyPayload, blobInfo, err := gotreesitter.UnwrapLanguageBlobVersionHeader(swiftBlob)
	if err != nil {
		return err
	}
	legacyCompressed, _, err := gotreesitter.UnwrapLanguageBlobEnvelope(legacyPayload)
	if err != nil {
		return err
	}
	missingTrailerEnvelope, err := gotreesitter.WrapLanguageBlobEnvelope(legacyCompressed)
	if err != nil {
		return err
	}
	missingTrailerBlob, err := withVersionHeader(missingTrailerEnvelope, blobInfo)
	if err != nil {
		return err
	}

	trailerPayload, trailerInfo, err := gotreesitter.UnwrapLanguageBlobVersionHeader(trailerBlob)
	if err != nil {
		return err
	}
	trailerCompressed, expectsTrailer, err := gotreesitter.UnwrapLanguageBlobEnvelope(trailerPayload)
	if err != nil {
		return err
	}
	if !expectsTrailer {
		return fmt.Errorf("encoded trailer fixture did not produce an envelope")
	}
	missingEnvelopeBlob, err := withVersionHeader(trailerCompressed, trailerInfo)
	if err != nil {
		return err
	}

	trailerRaw, err := ungzip(trailerCompressed)
	if err != nil {
		return err
	}
	trailerStart, err := gobMessageEnd(trailerRaw)
	if err != nil {
		return err
	}
	corruptTrailerRaw := bytes.Clone(trailerRaw)
	if trailerStart >= len(corruptTrailerRaw) {
		return fmt.Errorf("trailer fixture did not contain trailer bytes")
	}
	trailerByteCount := len(trailerRaw) - trailerStart
	if trailerByteCount < 64*1024 {
		return fmt.Errorf("encoded trailer is %d bytes, want at least 65536", trailerByteCount)
	}
	corruptTrailerRaw[trailerStart] ^= 0xff
	corruptTrailerBlob, err := wrapCompressedBlob(gzipData(corruptTrailerRaw), trailerInfo, true)
	if err != nil {
		return err
	}
	trailingTrailerBlob, err := wrapCompressedBlob(gzipData(append(bytes.Clone(trailerRaw), 0x01, 0x02)), trailerInfo, true)
	if err != nil {
		return err
	}

	badVersionPayload := bytes.Clone(trailerPayload)
	badVersionPayload[8] = 0
	badVersionPayload[9] = 2
	badVersionBlob, err := withVersionHeader(badVersionPayload, trailerInfo)
	if err != nil {
		return err
	}
	badFlagsPayload := bytes.Clone(trailerPayload)
	badFlagsPayload[10] = 0
	badFlagsPayload[11] = 0
	badFlagsBlob, err := withVersionHeader(badFlagsPayload, trailerInfo)
	if err != nil {
		return err
	}
	badLengthPayload := append(bytes.Clone(trailerPayload), 0x00)
	badLengthBlob, err := withVersionHeader(badLengthPayload, trailerInfo)
	if err != nil {
		return err
	}
	badGzipPayload := bytes.Clone(trailerPayload)
	badGzipPayload[20] = 0
	badGzipBlob, err := withVersionHeader(badGzipPayload, trailerInfo)
	if err != nil {
		return err
	}

	badHeaderSchema := bytes.Clone(trailerBlob)
	badHeaderSchema[8] = 0
	badHeaderSchema[9] = 2
	badHeaderGeneratorLength := []byte{
		'G', 'T', 'S', 'V', 'E', 'R', '1', 0,
		0, 1,
		0, 0, 0, byte(gotreesitter.BlobRuntimeVersion),
		0x03, 0xe8,
	}
	unsupportedRuntimeHeader, err := gotreesitter.WrapLanguageBlobVersionHeader(
		trailerPayload,
		gotreesitter.BlobRuntimeVersion+1,
		trailerInfo.GeneratorVersion,
	)
	if err != nil {
		return err
	}
	truncatedHeader := []byte{'G', 'T', 'S', 'V', 'E', 'R', '1', 0}

	corruptChecksum := bytes.Clone(legacyCompressed)
	if len(corruptChecksum) < 8 {
		return fmt.Errorf("Swift compressed blob is too short for a gzip checksum")
	}
	corruptChecksum[len(corruptChecksum)-8] ^= 0xff
	corruptChecksumBlob, err := wrapCompressedBlob(corruptChecksum, blobInfo, false)
	if err != nil {
		return err
	}
	if len(legacyCompressed) < 8 {
		return fmt.Errorf("Swift compressed blob is too short for a gzip footer")
	}
	truncatedGzip, err := wrapCompressedBlob(legacyCompressed[:len(legacyCompressed)-8], blobInfo, false)
	if err != nil {
		return err
	}
	malformedChecksum := gzipData([]byte("not a gob stream"))
	malformedChecksum[len(malformedChecksum)-8] ^= 0xff

	validTrailerRaw := gzipData(trailerRaw)
	validTrailerNoEnvelope, err := withVersionHeader(validTrailerRaw, trailerInfo)
	if err != nil {
		return err
	}

	cases := []struct {
		name string
		blob []byte
	}{
		{name: "swift-valid-legacy", blob: swiftBlob},
		{name: "trailer-valid-envelope", blob: trailerBlob},
		{name: "trailer-out-of-range-entry", blob: invalidTrailerBlob},
		{name: "envelope-requires-missing-trailer", blob: missingTrailerBlob},
		{name: "trailer-requires-envelope", blob: missingEnvelopeBlob},
		{name: "trailer-malformed", blob: corruptTrailerBlob},
		{name: "trailer-trailing-bytes", blob: trailingTrailerBlob},
		{name: "envelope-version", blob: badVersionBlob},
		{name: "envelope-flags", blob: badFlagsBlob},
		{name: "envelope-length", blob: badLengthBlob},
		{name: "envelope-gzip-header", blob: badGzipBlob},
		{name: "version-header-truncated", blob: truncatedHeader},
		{name: "version-header-schema", blob: badHeaderSchema},
		{name: "version-header-generator-length", blob: badHeaderGeneratorLength},
		{name: "version-header-runtime-too-new", blob: unsupportedRuntimeHeader},
		{name: "gzip-checksum", blob: corruptChecksumBlob},
		{name: "gzip-truncated-footer", blob: truncatedGzip},
		{name: "malformed-gob-checksum", blob: malformedChecksum},
		{name: "malformed-gob", blob: gzipData([]byte("not a gob stream"))},
		{name: "trailer-without-envelope", blob: validTrailerNoEnvelope},
	}
	for _, testCase := range cases {
		if testCase.name == "trailer-valid-envelope" {
			if err := reportTrailerCase(testCase.name, testCase.blob, int(trailerEntries), trailerByteCount); err != nil {
				return err
			}
			continue
		}
		reportCase(testCase.name, testCase.blob)
	}

	originalLimit := gotreesitter.MaxDecompressedBlobSize
	gotreesitter.MaxDecompressedBlobSize = 128
	defer func() { gotreesitter.MaxDecompressedBlobSize = originalLimit }()
	reportCase("malformed-gob-at-limit", gzipData(bytes.Repeat([]byte("x"), 128)))
	reportCase("malformed-gob-over-limit", gzipData(bytes.Repeat([]byte("x"), 129)))
	reportCase("valid-Swift-over-limit", swiftBlob)
	reportCase("large-trailer-over-limit", trailerBlob)

	return nil
}

func reportCase(name string, blob []byte) {
	_, err := gotreesitter.LoadLanguage(blob)
	if err == nil {
		fmt.Printf("case\t%s\tOK\ttoo_large=false\n", name)
		return
	}
	fmt.Printf("case\t%s\tERROR\ttoo_large=%t\t%s\n", name, errors.Is(err, gotreesitter.ErrDecompressedBlobTooLarge), err)
}

func reportTrailerCase(name string, blob []byte, expectedEntries, trailerBytes int) error {
	language, err := gotreesitter.LoadLanguage(blob)
	if err != nil {
		return fmt.Errorf("case %s failed to load, too_large=%t: %w", name, errors.Is(err, gotreesitter.ErrDecompressedBlobTooLarge), err)
	}
	count := len(language.LargeStateGotos)
	if count != expectedEntries {
		return fmt.Errorf("case %s loaded %d trailer entries, want %d", name, count, expectedEntries)
	}
	fmt.Printf("case\t%s\tOK\tentries=%d\ttrailer_bytes=%d\n", name, count, trailerBytes)
	return nil
}

func withVersionHeader(payload []byte, info gotreesitter.LanguageBlobInfo) ([]byte, error) {
	if !info.HasHeader {
		return bytes.Clone(payload), nil
	}
	return gotreesitter.WrapLanguageBlobVersionHeader(payload, info.MinRuntimeVersion, info.GeneratorVersion)
}

func wrapCompressedBlob(compressed []byte, info gotreesitter.LanguageBlobInfo, withEnvelope bool) ([]byte, error) {
	payload := compressed
	if withEnvelope {
		var err error
		payload, err = gotreesitter.WrapLanguageBlobEnvelope(compressed)
		if err != nil {
			return nil, err
		}
	}
	return withVersionHeader(payload, info)
}

func gzipData(raw []byte) []byte {
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	_, _ = writer.Write(raw)
	_ = writer.Close()
	return buffer.Bytes()
}

func ungzip(compressed []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

type exactByteReader struct {
	*bytes.Reader
}

func (r exactByteReader) ReadByte() (byte, error) {
	return r.Reader.ReadByte()
}

func gobMessageEnd(raw []byte) (int, error) {
	reader := exactByteReader{Reader: bytes.NewReader(raw)}
	var language gotreesitter.Language
	if err := gob.NewDecoder(reader).Decode(&language); err != nil {
		return 0, err
	}
	return len(raw) - reader.Len(), nil
}
