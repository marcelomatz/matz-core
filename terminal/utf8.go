package terminal

import "unicode/utf8"

// UTF8Carry decodifica fluxos de bytes de PTY preservando sequencias multibyte
// que foram cortadas na fronteira entre duas leituras. Nao e seguro para uso
// concorrente: cada sessao possui a sua propria instancia.
type UTF8Carry struct {
	pending []byte
}

// Decode devolve a maior string cujo final nao corta um caractere UTF-8 valido
// e retem os bytes iniciais de uma sequencia incompleta para a proxima chamada.
// Bytes invalidos sao repassados sem alteracao (nunca ficam retidos).
func (d *UTF8Carry) Decode(p []byte) string {
	if len(p) == 0 && len(d.pending) == 0 {
		return ""
	}
	data := p
	if len(d.pending) > 0 {
		data = make([]byte, 0, len(d.pending)+len(p))
		data = append(data, d.pending...)
		data = append(data, p...)
		d.pending = d.pending[:0]
	}

	cut := len(data)
	// Uma sequencia valida tem no maximo UTFMax bytes; so os ultimos UTFMax-1
	// bytes podem ser o inicio de uma sequencia incompleta.
	for i := len(data) - 1; i >= 0 && i >= len(data)-(utf8.UTFMax-1); i-- {
		if !utf8.RuneStart(data[i]) {
			continue
		}
		if !utf8.FullRune(data[i:]) {
			cut = i
		}
		break
	}
	if cut < len(data) {
		d.pending = append(d.pending, data[cut:]...)
	}
	return string(data[:cut])
}

// Flush devolve (e descarta) quaisquer bytes retidos, usado quando o fluxo termina.
func (d *UTF8Carry) Flush() string {
	if len(d.pending) == 0 {
		return ""
	}
	out := string(d.pending)
	d.pending = d.pending[:0]
	return out
}
