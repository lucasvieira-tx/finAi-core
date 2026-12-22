package statement

import (
	"testing"
)

func TestRedact(t *testing.T) {
	r := NewRedactor([]string{"João Lucas Vieira", "Joao L Vieira"})
	cases := []struct {
		in, want string
		kinds    Counts
	}{
		// valores e datas ficam intactos
		{"05/11 IFOOD *RESTAURANTE -45,90", "05/11 IFOOD *RESTAURANTE -45,90", Counts{}},
		{"Saldo em 30/11/2026 R$ 1.234.567,89", "Saldo em 30/11/2026 R$ 1.234.567,89", Counts{}},
		{"05 NOV SALARIO 1234567,89", "05 NOV SALARIO 1234567,89", Counts{}},

		// documentos
		{"Titular: JOÃO LUCAS VIEIRA CPF 123.456.789-01", "Titular: [você] CPF [cpf]", Counts{KindOwner: 1, KindCPF: 1}},
		{"CPF ***.456.789-** 22/12/2026", "CPF [cpf] 22/12/2026", Counts{KindCPF: 1}},
		{"CPF 12345678901 em 01/12", "CPF [cpf] em 01/12", Counts{KindCPF: 1}},
		{"05/11 PAGAMENTO 12.345.678/0001-90 -10,00", "05/11 PAGAMENTO [cnpj] -10,00", Counts{KindCNPJ: 1}},

		// conta, cartão, contato
		{"Agência 0001 Conta 12345678-9 30/11", "[conta] [conta] 30/11", Counts{KindAccount: 2}},
		{"Ag: 1234-5 C/C: 98765-4", "[conta] [conta]", Counts{KindAccount: 2}},
		{"Conta 123,45 01/12", "Conta 123,45 01/12", Counts{}},
		{"05/11 COMPRA CARTAO **** 1234 -89,90", "05/11 COMPRA CARTAO [cartão] -89,90", Counts{KindCard: 1}},
		{"05/11 COMPRA DEBITO FINAL 4321 -10,00", "05/11 COMPRA DEBITO [cartão] -10,00", Counts{KindCard: 1}},
		{"Cartão 5502 1234 5678 9012 12/2026", "Cartão [cartão] 12/2026", Counts{KindCard: 1}},
		{"Cartão 5502********9012 12/2026", "Cartão [cartão] 12/2026", Counts{KindCard: 1}},
		{"05/11 PIX joao.vieira@gmail.com -10,00", "05/11 PIX [email] -10,00", Counts{KindEmail: 1}},
		{"Ligue (11) 91234-5678 ou 0800 123 4567 até 31/12", "Ligue [tel] ou [tel] até 31/12", Counts{KindPhone: 2}},
		{"05/11 PIX CHAVE 123e4567-e89b-12d3-a456-426614174000 -5,00", "05/11 PIX CHAVE [chave] -5,00", Counts{KindKey: 1}},
		{"05/11 AUTENTICACAO 99887766554433221 -5,00", "05/11 AUTENTICACAO [n] -5,00", Counts{KindNumber: 1}},

		// seu nome, com variações
		{"05/11 PIX ENVIADO JOAO LUCAS VIEIRA -500,00", "05/11 PIX ENVIADO [você] -500,00", Counts{KindOwner: 1}},
		{"05/11 TED RECEBIDA Joao L Vieira 1.000,00", "05/11 TED RECEBIDA [você] 1.000,00", Counts{KindOwner: 1}},
		{"05/11 PIX joão   lucas   vieira 1,00", "05/11 PIX [você] 1,00", Counts{KindOwner: 1}},
		// "Vieira" sozinho não é o nome inteiro
		{"05/11 VIEIRA MATERIAIS -30,00", "05/11 VIEIRA MATERIAIS -30,00", Counts{}},

		// nomes de terceiros em Pix/TED
		{"05/11 PIX ENVIADO MARIA DA SILVA -45,90", "05/11 PIX ENVIADO [pessoa] -45,90", Counts{KindPerson: 1}},
		{"05/11 Pix recebido de José D'Ávila 120,00", "05/11 Pix recebido de [pessoa] 120,00", Counts{KindPerson: 1}},
		{"Transferência enviada para Ana 05/11 -10,00", "Transferência enviada para [pessoa] 05/11 -10,00", Counts{KindPerson: 1}},
		{"05/11 PIX - ENVIADO: PEDRO ALVES R$ 50,00", "05/11 PIX - ENVIADO: [pessoa] R$ 50,00", Counts{KindPerson: 1}},
		// empresas ficam
		{"05/11 PIX ENVIADO PADARIA SAO JOSE LTDA -12,00", "05/11 PIX ENVIADO PADARIA SAO JOSE LTDA -12,00", Counts{}},
		{"05/11 PIX ENVIADO IFOOD -12,00", "05/11 PIX ENVIADO IFOOD -12,00", Counts{}},
		{"05/11 PIX ACME 12.345.678/0001-90 -12,00", "05/11 PIX ACME [cnpj] -12,00", Counts{KindCNPJ: 1}},
		// sem nome depois do Pix
		{"05/11 PIX -12,00", "05/11 PIX -12,00", Counts{}},
		// "pix" no meio de outra palavra não conta
		{"05/11 PIXEL STUDIO -12,00", "05/11 PIXEL STUDIO -12,00", Counts{}},
	}
	for _, tc := range cases {
		got, counts := r.Redact(tc.in)
		if got != tc.want {
			t.Errorf("Redact(%q)\n got %q\nwant %q", tc.in, got, tc.want)
			continue
		}
		for k, n := range tc.kinds {
			if counts[k] != n {
				t.Errorf("Redact(%q): %s = %d, want %d (all %v)", tc.in, k, counts[k], n, counts)
			}
		}
		if counts.Total() != tc.kinds.Total() {
			t.Errorf("Redact(%q): counts %v, want %v", tc.in, counts, tc.kinds)
		}
	}
}

func TestCountsDescribe(t *testing.T) {
	c := Counts{KindOwner: 3, KindCPF: 1, KindPerson: 12}
	if got, want := c.Describe(), "seu nome (3×), CPF (1×), nomes em Pix/TED (12×)"; got != want {
		t.Errorf("Describe = %q, want %q", got, want)
	}
	if got := (Counts{}).Describe(); got != "" {
		t.Errorf("Describe vazio = %q", got)
	}
}

func TestIsMovement(t *testing.T) {
	yes := []string{
		"05/11 IFOOD -45,90", "45,90", "1.234,56", "05 NOV 2026", "5 de novembro", "05/NOV UBER",
		"Período: 01/09/2026 a 30/11/2026", "R$ 10,00", "12 MARÇO",
	}
	no := []string{
		"JOÃO LUCAS VIEIRA", "CPF 123.456.789-01", "Agência 0001 Conta 12345-6",
		"Rua das Flores, 123 - Centro", "SAC 0800 123 4567", "Ouvidoria: ligue para nós",
		"10 MARCAS", "2 SETORES", "Página 1 de 3", "1234",
	}
	for _, s := range yes {
		if !IsMovement(s) {
			t.Errorf("IsMovement(%q) = false, want true", s)
		}
	}
	for _, s := range no {
		if IsMovement(s) {
			t.Errorf("IsMovement(%q) = true, want false", s)
		}
	}
}
