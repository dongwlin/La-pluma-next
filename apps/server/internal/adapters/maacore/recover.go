package maacore

import (
	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

func (c *Core) recoverSessionAfterFault(faulted *maa.Session) {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	if c.closing || c.reloading || c.native == nil || c.session != faulted || !c.lastConnSet {
		c.mu.Unlock()
		return
	}
	nativeCore := c.native
	conn := cloneCoreConnection(c.lastConn)
	signature, sigErr := connectionSignature(conn)
	options, optErr := sessionOptions(conn)
	if sigErr != nil || optErr != nil {
		c.mu.Unlock()
		return
	}
	c.session = nil
	c.connSig = ""
	c.connected = false
	c.mu.Unlock()

	_ = closeSessionWithBudget(faulted, sessionDestroyBudget)
	next, err := nativeCore.NewSession(maa.SessionOptions{Options: options})
	if err != nil {
		return
	}
	c.mu.Lock()
	if c.closing || c.native != nativeCore {
		c.mu.Unlock()
		_ = closeSessionWithBudget(next, sessionDestroyBudget)
		return
	}
	c.session = next
	c.connSig = signature
	c.poisoned = false
	c.faultCause = ""
	c.mu.Unlock()
	c.startPump(next)
}
