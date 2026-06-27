import { useCallback, useEffect, useState } from 'react';

import type { ProposalResponse } from './api';

const pendingStorageKey = 'ackordion_pending_proposals';
const maxStoredProposals = 12;

export type PendingProposal = {
  id: string;
  kind: ProposalResponse['kind'];
  status: ProposalResponse['status'];
  label: string;
  submittedAt: string;
};

type PendingProposalMap = Record<string, PendingProposal[]>;

export function usePendingProposals(accountID?: string) {
  const [proposals, setProposals] = useState<PendingProposal[]>(() =>
    accountID ? readPendingProposals(accountID) : [],
  );

  useEffect(() => {
    setProposals(accountID ? readPendingProposals(accountID) : []);
  }, [accountID]);

  const rememberProposal = useCallback(
    (proposal: ProposalResponse) => {
      if (!accountID) {
        return;
      }

      const next = rememberPendingProposal(accountID, proposal);
      setProposals(next);
    },
    [accountID],
  );

  return { proposals, rememberProposal };
}

function readPendingProposals(accountID: string): PendingProposal[] {
  return readPendingProposalMap()[accountID] ?? [];
}

function rememberPendingProposal(accountID: string, proposal: ProposalResponse): PendingProposal[] {
  const stored = readPendingProposalMap();
  const nextProposal: PendingProposal = {
    id: proposal.id,
    kind: proposal.kind,
    status: proposal.status,
    label: proposalLabel(proposal),
    submittedAt: proposal.created_at,
  };
  const withoutDuplicate = (stored[accountID] ?? []).filter((item) => item.id !== proposal.id);
  const next = [nextProposal, ...withoutDuplicate]
    .filter((item) => item.status === 'pending')
    .slice(0, maxStoredProposals);

  stored[accountID] = next;
  writePendingProposalMap(stored);

  return next;
}

function readPendingProposalMap(): PendingProposalMap {
  if (typeof localStorage === 'undefined') {
    return {};
  }

  try {
    const raw = localStorage.getItem(pendingStorageKey);

    if (!raw) {
      return {};
    }

    return JSON.parse(raw) as PendingProposalMap;
  } catch {
    return {};
  }
}

function writePendingProposalMap(value: PendingProposalMap) {
  if (typeof localStorage === 'undefined') {
    return;
  }

  localStorage.setItem(pendingStorageKey, JSON.stringify(value));
}

function proposalLabel(proposal: ProposalResponse): string {
  if (proposal.kind === 'new') {
    return proposal.title || proposal.slug || 'Новая страница';
  }

  return proposal.summary || proposal.page_id || 'Правка страницы';
}
