package pipeline

type Mailbox[S Surface] chan Picture[S]

func NewMailbox[S Surface]() Mailbox[S] { return make(Mailbox[S], 1) }

func (m Mailbox[S]) Put(latest Picture[S]) {
	for {
		select {
		case m <- latest:
			return
		default:
			m.Discard()
		}
	}
}

func (m Mailbox[S]) Discard() {
	select {
	case outdated := <-m:
		outdated.Surface.Release()
	default:
	}
}
