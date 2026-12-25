// SPDX-License-Identifier: Elastic-2.0

import type { Folder, Mailbox } from '@mail-manager/api-client'

export const maxProposalFolders = 20

/**
 * The names to choose from: the folders of the server, and the chosen ones it no longer lists, so
 * that the person can take them out.
 */
export function folderNames(folders: Folder[], mailbox: Mailbox): string[] {
  const chosen = [...mailbox.proposal_folders, mailbox.archive_folder ?? '']
  return [...new Set([...folders.map((folder) => folder.name), ...chosen])].filter(Boolean)
}
