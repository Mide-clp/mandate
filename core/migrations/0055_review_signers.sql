-- The closer look answers on the signers too (propose, watch or decline,
-- with its reasons); a threshold suggestion follows that answer.
alter table mandate.review add column if not exists signers jsonb;

-- A breach the sale investigation declined may be looked into again when a
-- later closer look proposes a change for its coin.
alter table mandate.breach add column if not exists reopened_at timestamptz;
