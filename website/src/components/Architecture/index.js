import React from 'react';
import styles from './styles.module.css';

export default function Architecture() {
  return (
    <div
      className={styles.diagram}
      role="img"
      aria-label="Typed RPC operations call a NETCONF session directly or through an optional pool. A pool owns sessions; each session owns a transport. The transport frames NETCONF messages over an SSH channel or TLS connection to the server."
    >
      <div className={styles.endpoint}>
        <strong>rpc</strong>
        <span>Typed operations</span>
      </div>
      <div className={styles.connector} aria-hidden="true">
        <span>Call directly or through a pool</span>
      </div>
      <div className={`${styles.layer} ${styles.pool}`}>
        <div className={styles.heading}>
          <strong>pool.Pool</strong>
          <span>Optional · owns sessions</span>
        </div>
        <div className={styles.acquisition}>
          <strong>pool.Session</strong>
          <span>Exclusive acquisition</span>
        </div>
        <div className={`${styles.layer} ${styles.session}`}>
          <div className={styles.heading}>
            <strong>netconf.Session</strong>
          </div>
          <div className={styles.description}>Hello exchange · RPC routing · Notifications</div>
          <div className={`${styles.layer} ${styles.transport}`}>
            <div className={styles.heading}>
              <strong>transport.Transport</strong>
            </div>
            <div className={styles.description}>Message transport interface</div>
            <div className={styles.framing}>
              <strong>transport.Framer</strong>
              <span>NETCONF 1.0 / 1.1 framing</span>
            </div>
            <div className={styles.connections}>
              <div className={styles.connection}>
                <strong>transport/ssh</strong>
                <span>SSH channel</span>
              </div>
              <div className={styles.connection}>
                <strong>transport/tls</strong>
                <span>TLS connection</span>
              </div>
            </div>
          </div>
        </div>
      </div>
      <div className={styles.connector} aria-hidden="true" />
      <div className={styles.endpoint}>
        <strong>NETCONF server</strong>
      </div>
    </div>
  );
}
