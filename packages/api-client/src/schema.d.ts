// Generated from api/openapi.yaml by `task generate:web-client`. Do not edit.

export interface paths {
    "/v1/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The signed-in person
         * @description Returns the person of the session with the settings.
         */
        get: operations["getMe"];
        put?: never;
        post?: never;
        /**
         * Delete the account
         * @description Deletes the person, the mailboxes, everything stored about them, also the rules and refused suggestions, the browsers that get notifications, and every session. Nothing changes in a mailbox.
         */
        delete: operations["deleteMe"];
        options?: never;
        head?: never;
        /**
         * Change the settings
         * @description Changes the language and the time zone. A field that is left out stays.
         */
        patch: operations["updateMe"];
        trace?: never;
    };
    "/v1/mailboxes": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The connected mailboxes
         * @description A person has at most 5 mailboxes, so the list has no pages.
         */
        get: operations["listMailboxes"];
        put?: never;
        /**
         * Connect a mailbox
         * @description Signs in by IMAP and opens the inbox before anything is stored. At most 5 tries in 10 minutes for one person.
         */
        post: operations["createMailbox"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/mailboxes/{mailbox_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        /**
         * One mailbox
         * @description The password is never returned.
         */
        get: operations["getMailbox"];
        put?: never;
        post?: never;
        /**
         * Remove a mailbox
         * @description Deletes what is stored about it, with the rules and refused suggestions of this mailbox. Nothing changes in the mailbox.
         */
        delete: operations["deleteMailbox"];
        options?: never;
        head?: never;
        /**
         * Change a mailbox
         * @description A new password is tried at the server first. A field that is left out stays. An empty archive folder, drafts folder or sender address forgets the choice.
         */
        patch: operations["updateMailbox"];
        trace?: never;
    };
    "/v1/mailboxes/{mailbox_id}/sync": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Look for new mail now
         * @description The server does the work afterwards and reports it on the event stream.
         */
        post: operations["syncMailbox"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/mailboxes/{mailbox_id}/folders": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        /**
         * The folders of a mailbox
         * @description Read from the server at the time of the request.
         */
        get: operations["listFolders"];
        put?: never;
        /**
         * Create a folder
         * @description Creates a folder at the server and subscribes to it. A folder that exists already counts as created. No folder is renamed or deleted.
         */
        post: operations["createFolder"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/mailboxes/{mailbox_id}/scan": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        /**
         * The scan of the inbox
         * @description The finished scan the overview shows, and a newer one that runs or failed.
         */
        get: operations["getScan"];
        put?: never;
        /**
         * Read the inbox
         * @description Reads the headers of the whole inbox afterwards and reports it on the event stream. When a scan runs, that one is returned. A failed one is deleted.
         */
        post: operations["startScan"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/mailboxes/{mailbox_id}/scan/stop": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Stop reading the inbox
         * @description Deletes the running scan and keeps the finished one.
         */
        post: operations["stopScan"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/mailboxes/{mailbox_id}/senders": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        /**
         * Who fills the inbox
         * @description The senders of the finished scan, the one with the most mails first. Empty before the first scan is done.
         */
        get: operations["listSenders"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/senders/{sender_id}/unsubscribe": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of a sender of the list.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                sender_id: string;
            };
            cookie?: never;
        };
        /**
         * Where to unsubscribe
         * @description Read from the newest mail of the sender that names an address, at the time of the request. Nothing is stored and nothing is sent.
         */
        get: operations["getUnsubscribe"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/mailboxes/{mailbox_id}/cleanups": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        /**
         * The last cleanups
         * @description The newest 20, without previews.
         */
        get: operations["listCleanups"];
        put?: never;
        /**
         * Preview a cleanup
         * @description Counts the mails of the finished scan that are still in the inbox and returns their number and a sample. Nothing changes in the mailbox. It replaces an older preview of the mailbox.
         */
        post: operations["createCleanup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/cleanups/{cleanup_id}/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The cleanup.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
                 */
                cleanup_id: components["parameters"]["CleanupID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start a cleanup
         * @description Starts a preview. A cleanup in any other state is returned unchanged.
         */
        post: operations["confirmCleanup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/cleanups/{cleanup_id}/stop": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The cleanup.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
                 */
                cleanup_id: components["parameters"]["CleanupID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Stop a cleanup
         * @description Stops a running one. What was done stays done. A cleanup in any other state is returned unchanged.
         */
        post: operations["stopCleanup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/days/{date}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * One day
         * @description The counts of the messages that arrived on this day in the time zone of the person, the lists with their numbers and the state of each mailbox.
         */
        get: operations["getDay"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/messages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The messages of a day
         * @description Newest first. With a category the messages of grouped lists are left out. With a list_id only the grouped messages of that list are returned.
         */
        get: operations["listMessages"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/messages/{message_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        /**
         * One message
         * @description The stored data of a message, without its text.
         */
        get: operations["getMessage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/messages/{message_id}/content": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        /**
         * The text of a mail
         * @description Read from the mailbox at the time of the request and returned as plain text. Nothing is stored. The answer is 409 message_gone when the mail is no longer in the inbox.
         */
        get: operations["getMessageContent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/messages/{message_id}/reply-proposals": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Ask the model for a reply
         * @description Reads the mail from the mailbox, asks the model and returns a proposed text with the recipient and the subject that a draft would get. Nothing is stored. The answer can take two minutes, so a proxy in front of the API has to wait at least 155 seconds. At most 10 proposals in 10 minutes for one person.
         */
        post: operations["proposeReply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/messages/{message_id}/drafts": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Save a reply as a draft
         * @description Writes a draft with the text into the drafts folder of the mailbox. The recipient, the subject and every header are read from the mail. Nothing is sent. After 502 draft_unconfirmed the draft may or may not be in the folder.
         */
        post: operations["createDraft"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/messages/{message_id}/actions": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * An action of your own choice
         * @description The action is confirmed at once. An open proposal of the message is dismissed.
         */
        post: operations["createAction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/actions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * The same action of your own choice for several messages
         * @description For a list of up to 100 messages, for example all of one mailing list. Every action is confirmed at once, and each message has its own result.
         */
        post: operations["createActions"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/actions/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Confirm proposals
         * @description Confirms up to 100 proposals. Each one has its own result.
         */
        post: operations["confirmActions"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/actions/dismiss": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Dismiss proposals
         * @description Dismisses up to 100 proposals. Nothing changes in the mailbox.
         */
        post: operations["dismissActions"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/actions/undo": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Undo what a rule did by itself
         * @description Puts up to 100 mails back into the inbox, unread again when the rule made them read. A rule does not touch them again by itself. not_open means that there is nothing to undo.
         */
        post: operations["undoActions"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The rules
         * @description In their order, the first that matches a mail decides. A person has at most 200 rules, so the list has no pages.
         */
        get: operations["listRules"];
        put?: never;
        /**
         * Add a rule
         * @description The rule also applies to the mail of the last 7 days that is still in the inbox and that you have not decided about. The trash is refused as the folder of a move.
         */
        post: operations["createRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * What a rule would match
         * @description Counts the mail of the last 7 days that is still in the inbox and not decided. Send a place for a new rule, or the rule_id of the rule you change. Nothing is stored.
         */
        post: operations["previewRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/{rule_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        get?: never;
        /**
         * Change a rule
         * @description Replaces the conditions, the category and the action. The place in the order stays. The trash is refused as the folder of a move. A rule that acts by itself is switched off.
         */
        put: operations["updateRule"];
        post?: never;
        /**
         * Delete a rule
         * @description Open proposals of the rule for mail of the last 7 days no longer apply. Proposals for older mail stay open. What the rule did not do yet is not done. Nothing changes in a mailbox.
         */
        delete: operations["deleteRule"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/{rule_id}/move": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Change the order
         * @description Puts the rule at a place of the list.
         */
        post: operations["moveRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/{rule_id}/preview": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        /**
         * What a rule would have done
         * @description The mail stored in the last 7 days that this rule decides in the current order, also mail that left the inbox or was decided. Read it before you switch the rule on.
         */
        get: operations["previewRuleSwitch"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/{rule_id}/switch-on": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Let a rule act by itself
         * @description From now on the rule archives, moves or marks as read the mail that is stored afterwards, without a click. Refused for keep, and with folder_not_allowed when the target is marked as the trash or for junk.
         */
        post: operations["switchRuleOn"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/{rule_id}/switch-off": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Stop a rule from acting by itself
         * @description What waits stays as a proposal, also of a held rule.
         */
        post: operations["switchRuleOff"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/{rule_id}/continue": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Carry out what a held rule waits with
         * @description Carries out all mail that waits and ends the hold. A rule that is not held is returned unchanged.
         */
        post: operations["continueRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rules/{rule_id}/runs": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Count what a rule would do to an inbox
         * @description Counts the mails of the whole inbox that this rule decides first and that you have not decided about, for mark_read only unread ones. The server counts afterwards and reports it on the event stream. Nothing changes before you confirm. It replaces a count of the mailbox that is not confirmed.
         */
        post: operations["createRuleRun"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rule-runs": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The last runs
         * @description The newest 20, with those that count or wait for their click.
         */
        get: operations["listRuleRuns"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rule-runs/{run_id}/sample": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        /**
         * Some of the counted mails
         * @description Up to ten of the newest, read from the server at the time of the request and not stored.
         */
        get: operations["getRuleRunSample"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rule-runs/{run_id}/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Carry out a run
         * @description Acts on exactly the counted mails. A run in any other state than preview is returned unchanged.
         */
        post: operations["confirmRuleRun"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rule-runs/{run_id}/stop": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Stop a run
         * @description Stops a running one, what was done stays done. A run that counts or waits for its click is deleted. A run in any other state is returned unchanged.
         */
        post: operations["stopRuleRun"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rule-runs/{run_id}/undo": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Undo a run
         * @description Puts all mails of an ended run back into the inbox, unread again when the run made them read. A run that cannot be undone is returned unchanged. run_open means that the mailbox still works on a run: try again in a moment.
         */
        post: operations["undoRuleRun"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rule-suggestions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Suggested rules
         * @description Worked out from your decisions when they are read. When the 5 latest decisions about similar mail are equal, a rule is suggested. At most 20, so the list has no pages.
         */
        get: operations["listRuleSuggestions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/rule-suggestions/{suggestion_id}/dismiss": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the suggestion.
                 * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
                 */
                suggestion_id: string;
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Do not suggest a rule again
         * @description Stores a hash of the conditions and the action.
         */
        post: operations["dismissRuleSuggestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push-subscriptions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The browsers that get notifications
         * @description A person has at most 10, so the list has no pages. The address at the push service and the keys are never returned.
         */
        get: operations["listPushSubscriptions"];
        put?: never;
        /**
         * Notify a browser
         * @description Stores the push subscription of a browser. The same endpoint of the same person again replaces the keys and the label and keeps the id. Answers push_off when the server has no key and push_subscription_limit for an 11th browser.
         */
        post: operations["createPushSubscription"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push-subscriptions/{subscription_id}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the entry.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
                 */
                subscription_id: string;
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Stop notifying a browser
         * @description Deletes the entry. The browser gets no notification any more.
         */
        delete: operations["deletePushSubscription"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Start the sign-in
         * @description Sends the browser to the OpenID Connect provider.
         */
        get: operations["startSignIn"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * End the sign-in
         * @description The redirect address at the provider.
         */
        get: operations["finishSignIn"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/logout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Sign out
         * @description Deletes the session and the cookie.
         */
        post: operations["signOut"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * What changed
         * @description Server-sent events named messages, mailboxes and cleanup, without data. Read the resource again when one arrives. cleanup stands for the scans, the cleanups and the runs of rules.
         */
        get: operations["streamEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /** @description An error with a stable code. */
        Problem: {
            /**
             * @description A short text.
             * @example Not found
             */
            title: string;
            /**
             * @description The HTTP status.
             * @example 404
             */
            status: number;
            /**
             * @description More about this case.
             * @example The mailbox is full.
             */
            detail?: string;
            code: components["schemas"]["ProblemCode"];
        };
        /**
         * @description What went wrong.
         * @example not_found
         * @enum {string}
         */
        ProblemCode: "unauthenticated" | "forbidden" | "not_found" | "invalid_request" | "too_large" | "rate_limited" | "method_not_allowed" | "internal" | "unavailable" | "mailbox_limit" | "mailbox_exists" | "host_not_allowed" | "connect_failed" | "tls_failed" | "sign_in_failed" | "inbox_unavailable" | "mailbox_unavailable" | "message_gone" | "move_not_supported" | "archive_unknown" | "action_open" | "trash_unknown" | "scan_needed" | "recipient_unknown" | "sender_unknown" | "drafts_unknown" | "draft_unconfirmed" | "model_unavailable" | "model_unusable" | "rule_limit" | "push_off" | "push_subscription_limit" | "folder_not_allowed" | "run_open";
        /**
         * @description A language of mail-manager.
         * @example de-DE
         * @enum {string}
         */
        Locale: "en-US" | "de-DE";
        /** @description The signed-in person. */
        Me: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
             */
            id: string;
            /**
             * @description The verified address.
             * @example user@example.com
             */
            email: string;
            /**
             * @description The name of the provider.
             * @example Alex
             */
            name: string;
            locale: components["schemas"]["Locale"];
            /**
             * @description An IANA time zone.
             * @example Europe/Berlin
             */
            time_zone: string;
            /**
             * @description Whether a model is set, so a reply can be proposed.
             * @example true
             */
            model_configured: boolean;
            /**
             * @description The key a browser subscribes with. Left out when notifications are off.
             * @example BNJxwH7YbXZ5ZbVv2yUEs4JOk7Lq3bX3nqXGxAQx6e3qYb0p9C4mY2lqkXw0m0J3x6Uu0m8x4yqWm1a2b3c4d5E
             */
            push_public_key?: string;
        };
        /** @description The settings to change. */
        MeUpdate: {
            locale?: components["schemas"]["Locale"];
            /**
             * @description An IANA time zone.
             * @example Europe/Berlin
             */
            time_zone?: string;
        };
        /**
         * @description How the connection is encrypted. tls is port 993, starttls is port 143.
         * @example tls
         * @enum {string}
         */
        Security: "tls" | "starttls";
        /**
         * @description After sign_in_failed nothing is tried until the person enters the password again.
         * @example active
         * @enum {string}
         */
        MailboxState: "active" | "sign_in_failed";
        /** @description A connected mailbox. */
        Mailbox: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
             */
            id: string;
            /**
             * @description The name you gave it.
             * @example Private
             */
            name: string;
            /**
             * @description The IMAP server.
             * @example mail.example.com
             */
            host: string;
            /**
             * @description The port.
             * @example 993
             */
            port: number;
            security: components["schemas"]["Security"];
            /**
             * @description The sign-in name.
             * @example user@example.com
             */
            username: string;
            state: components["schemas"]["MailboxState"];
            /**
             * @description Where archive moves a mail.
             * @example Archive
             */
            archive_folder?: string;
            /**
             * @description Where a draft is saved.
             * @example Drafts
             */
            drafts_folder?: string;
            /**
             * @description The From of a draft. The sign-in name when it is an address and no other one is stored.
             * @example user@example.com
             */
            sender_address?: string;
            /**
             * @description The folders the model may propose.
             * @example [
             *       "Invoices"
             *     ]
             */
            proposal_folders: string[];
            /**
             * @description Whether the server can move mail.
             * @example true
             */
            move_supported: boolean;
            /**
             * Format: date-time
             * @description The last look for mail.
             * @example 2026-12-25T08:00:00Z
             */
            last_synced_at?: string;
            /**
             * @description Why the last look failed.
             * @example connect_failed
             */
            error_code?: string;
        };
        /** @description The mailboxes of the person. */
        MailboxList: {
            /** @description The mailboxes. */
            items: components["schemas"]["Mailbox"][];
        };
        /** @description How to reach a mailbox. */
        MailboxCreate: {
            /**
             * @description A name for you.
             * @example Private
             */
            name: string;
            /**
             * @description The IMAP server.
             * @example mail.example.com
             */
            host: string;
            /**
             * @description 993 with tls or 143 with starttls.
             * @example 993
             */
            port: number;
            security: components["schemas"]["Security"];
            /**
             * @description The sign-in name.
             * @example user@example.com
             */
            username: string;
            /**
             * Format: password
             * @description The password.
             * @example secret
             */
            password: string;
        };
        /** @description What to change. */
        MailboxUpdate: {
            /**
             * @description A name for you.
             * @example Private
             */
            name?: string;
            /**
             * Format: password
             * @description The new password.
             * @example secret
             */
            password?: string;
            /**
             * @description Where archive moves a mail.
             * @example Archive
             */
            archive_folder?: string;
            /**
             * @description Where a draft is saved.
             * @example Drafts
             */
            drafts_folder?: string;
            /**
             * @description The From of a draft, a bare mail address.
             * @example user@example.com
             */
            sender_address?: string;
            /**
             * @description The folders the model may propose.
             * @example [
             *       "Invoices"
             *     ]
             */
            proposal_folders?: string[];
        };
        /** @description A folder of a mailbox. */
        Folder: {
            /**
             * @description The name at the server.
             * @example Archive
             */
            name: string;
            /**
             * @description The server marks it as the archive.
             * @example true
             */
            archive: boolean;
            /**
             * @description The server marks it as the trash.
             * @example false
             */
            trash: boolean;
            /**
             * @description The server marks it for drafts.
             * @example false
             */
            drafts: boolean;
        };
        /** @description The folders without the inbox. */
        FolderList: {
            /** @description The folders. */
            items: components["schemas"]["Folder"][];
            /**
             * @description Whether the server can move mail.
             * @example true
             */
            move_supported: boolean;
        };
        /**
         * @description What a message is.
         * @example needs_you
         * @enum {string}
         */
        Category: "needs_you" | "info" | "newsletter" | "automated";
        /**
         * @description A category, or the messages without a summary.
         * @example needs_you
         * @enum {string}
         */
        Group: "needs_you" | "info" | "newsletter" | "automated" | "not_summarized";
        /** @description How many messages each group has. A message counts in its category. The messages of lists count as automated unless a rule says otherwise. */
        DayCounts: {
            /**
             * @description Messages that need you.
             * @example 2
             */
            needs_you: number;
            /**
             * @description Good to know.
             * @example 5
             */
            info: number;
            /**
             * @description Newsletters and advertising.
             * @example 7
             */
            newsletter: number;
            /**
             * @description Automatic messages.
             * @example 600
             */
            automated: number;
            /**
             * @description Without a summary.
             * @example 1
             */
            not_summarized: number;
        };
        /** @description The messages of one mailing list on one day. */
        DayList: {
            /**
             * @description The List-Id.
             * @example project.example.github.com
             */
            list_id: string;
            /**
             * @description All messages of the day.
             * @example 412
             */
            count: number;
            /**
             * @description Not read yet.
             * @example 400
             */
            unread: number;
            /**
             * @description Still in the inbox.
             * @example 410
             */
            in_inbox: number;
            /**
             * @description Messages with a proposal that waits for a click.
             * @example 400
             */
            open_proposals: number;
        };
        /** @description One day. */
        Day: {
            /**
             * Format: date
             * @description The day.
             * @example 2026-12-25
             */
            date: string;
            counts: components["schemas"]["DayCounts"];
            /** @description The lists, the largest first. */
            lists: components["schemas"]["DayList"][];
            /** @description The mailboxes with their state. */
            mailboxes: components["schemas"]["Mailbox"][];
            /** @description What the rules did by themselves with the mail of the day, one entry per rule. */
            automatic: components["schemas"]["DayAutomatic"][];
        };
        /** @description What one rule did by itself with the mail of one day. */
        DayAutomatic: {
            /**
             * Format: uuid
             * @description Left out for a deleted rule.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
             */
            rule_id?: string;
            /**
             * @description Mails that are done.
             * @example 412
             */
            done: number;
            /**
             * @description Mails that failed.
             * @example 0
             */
            failed: number;
            /**
             * @description Mails that can be undone.
             * @example 412
             */
            undoable: number;
        };
        /**
         * @description What happens in the mailbox.
         * @example archive
         * @enum {string}
         */
        ActionKind: "archive" | "move" | "mark_read";
        /**
         * @description Only a click turns proposed into confirmed.
         * @example proposed
         * @enum {string}
         */
        ActionState: "proposed" | "confirmed" | "done" | "failed" | "dismissed" | "obsolete";
        /** @description An action on a message. */
        Action: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e71
             */
            id: string;
            kind: components["schemas"]["ActionKind"];
            /**
             * @description The folder of a move.
             * @example Invoices
             */
            target_folder?: string;
            /**
             * @description Who proposed it.
             * @example model
             * @enum {string}
             */
            proposed_by: "model" | "person" | "rule";
            state: components["schemas"]["ActionState"];
            /**
             * @description Why it failed.
             * @example move_not_supported
             */
            error_code?: string;
            /**
             * @description A rule does it without a click. Left out means no.
             * @example true
             */
            automatic?: boolean;
            /**
             * @description The mail is also marked as read. Left out means no.
             * @example false
             */
            also_mark_read?: boolean;
            undo_state?: components["schemas"]["UndoState"];
            /**
             * @description Why the undo failed.
             * @example message_gone
             */
            undo_error_code?: string;
        };
        /**
         * @description The undo of an action of a rule.
         * @example done
         * @enum {string}
         */
        UndoState: "requested" | "done" | "failed";
        /** @description An action of your own choice. */
        ActionCreate: {
            kind: components["schemas"]["ActionKind"];
            /**
             * @description Required for move and only for move.
             * @example Invoices
             */
            target_folder?: string;
        };
        /** @description One action for several messages. */
        ActionsCreate: {
            /**
             * @description The messages.
             * @example [
             *       "01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70"
             *     ]
             */
            message_ids: string[];
            kind: components["schemas"]["ActionKind"];
            /**
             * @description Required for move and only for move.
             * @example Invoices
             */
            target_folder?: string;
        };
        /** @description Proposals. */
        ActionIDs: {
            /**
             * @description The ids of the actions.
             * @example [
             *       "01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e71"
             *     ]
             */
            ids: string[];
        };
        /** @description What happened to one id. */
        Result: {
            /**
             * Format: uuid
             * @description The id of the request.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e71
             */
            id: string;
            /**
             * @description not_open means that the proposal is already decided or gone.
             * @example confirmed
             * @enum {string}
             */
            result: "confirmed" | "dismissed" | "undo_requested" | "not_found" | "not_open" | "move_not_supported" | "archive_unknown" | "action_open";
        };
        /** @description One result per id. */
        ResultList: {
            /** @description The results in the order of the request. */
            items: components["schemas"]["Result"][];
        };
        /**
         * @description grouped is a message of a list, which gets no summary. ruled is a message that a rule decided, which gets no summary either. The model sees both only when a person asks for a reply.
         * @example summarized
         * @enum {string}
         */
        MessageState: "pending" | "summarized" | "failed" | "grouped" | "ruled";
        /** @description What is stored about a mail. */
        Message: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
             */
            id: string;
            /**
             * Format: uuid
             * @description The mailbox.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
             */
            mailbox_id: string;
            /**
             * @description The name of the sender.
             * @example Jamie
             */
            sender_name: string;
            /**
             * @description The address of the sender.
             * @example jamie@example.com
             */
            sender_address: string;
            /**
             * @description The subject.
             * @example Invoice 42
             */
            subject: string;
            /**
             * Format: date-time
             * @description When it arrived.
             * @example 2026-12-25T08:00:00Z
             */
            received_at: string;
            /**
             * @description Read in the mailbox.
             * @example false
             */
            seen: boolean;
            /**
             * @description Still in the inbox.
             * @example true
             */
            in_inbox: boolean;
            state: components["schemas"]["MessageState"];
            category?: components["schemas"]["Category"];
            /**
             * @description The summary of the model.
             * @example An invoice of 42 euros is due on January 8.
             */
            summary?: string;
            /**
             * @description The model of the summary.
             * @example llama3.2:3b
             */
            model?: string;
            /**
             * @description The List-Id.
             * @example project.example.github.com
             */
            list_id?: string;
            /**
             * @description Why GitHub sent it. Several reasons are separated by spaces.
             * @example mention subscribed
             */
            github_reason?: string;
            github_kind?: components["schemas"]["GitHubKind"];
            /**
             * @description The owner of the repository, from the List-Id.
             * @example example
             */
            github_owner?: string;
            /**
             * @description The repository, from the List-Id.
             * @example project
             */
            github_repository?: string;
            /**
             * @description The addresses of To and Cc.
             * @example [
             *       "user@example.com"
             *     ]
             */
            recipients: string[];
            /**
             * Format: uuid
             * @description The rule that decided.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
             */
            rule_id?: string;
            action?: components["schemas"]["Action"];
        };
        /** @description A page of messages. */
        MessagePage: {
            /** @description The messages. */
            items: components["schemas"]["Message"][];
            /**
             * @description Left out on the last page.
             * @example MTc5ODE5MjgwMDAwMDAwMCww
             */
            next_cursor?: string;
        };
        /** @description The text of a mail. */
        Content: {
            /**
             * @description Plain text.
             * @example Hello, the invoice is attached.
             */
            text: string;
            /**
             * @description The mail is longer than what was read.
             * @example false
             */
            truncated: boolean;
        };
        /** @description A new folder. */
        FolderCreate: {
            /**
             * @description The name without the separator of the server.
             * @example GitHub
             */
            name: string;
            /**
             * @description The folder it goes into.
             * @example Archive
             */
            parent?: string;
        };
        /**
         * @description What a mail of GitHub is about.
         * @example release
         * @enum {string}
         */
        GitHubKind: "issue" | "pull_request" | "release" | "ci";
        /**
         * @description What a rule proposes. keep leaves the mail in the inbox.
         * @example keep
         * @enum {string}
         */
        RuleAction: "keep" | "archive" | "move" | "mark_read";
        /** @description The conditions of a rule, all of which must match, and what the rule says about the mail. At least one condition is set. Upper and lower case do not matter. */
        RuleInput: {
            /**
             * Format: uuid
             * @description Only this mailbox. Required for move.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
             */
            mailbox_id?: string;
            /**
             * @description An address or a domain with its subdomains.
             * @example notifications@github.com
             */
            sender?: string;
            /**
             * @description An address or a domain of To or Cc.
             * @example team@example.com
             */
            recipient?: string;
            /**
             * @description Text the subject holds.
             * @example Release
             */
            subject?: string;
            /**
             * @description The List-Id.
             * @example project.example.github.com
             */
            list_id?: string;
            /**
             * @description The owner of the repository.
             * @example example
             */
            github_owner?: string;
            /**
             * @description The repository. Needs its owner.
             * @example project
             */
            github_repository?: string;
            /**
             * @description One reason GitHub names.
             * @example mention
             */
            github_reason?: string;
            github_kind?: components["schemas"]["GitHubKind"];
            category: components["schemas"]["Category"];
            action: components["schemas"]["RuleAction"];
            /**
             * @description Required for move and only for move.
             * @example GitHub
             */
            target_folder?: string;
            /**
             * @description Notify by web push about a new mail that matches. Only for the action keep, off when left out.
             * @example false
             */
            notify?: boolean;
            /**
             * @description Only for archive and move: also mark the mail as read. Left out means no.
             * @example false
             */
            also_mark_read?: boolean;
        };
        /**
         * @description Where a new rule goes in the order.
         * @example last
         * @enum {string}
         */
        RulePlace: "first" | "last";
        /** @description A new rule. */
        RuleCreate: components["schemas"]["RuleInput"] & {
            place: components["schemas"]["RulePlace"];
        };
        /** @description A rule to try. */
        RulePreviewRequest: components["schemas"]["RuleInput"] & {
            place?: components["schemas"]["RulePlace"];
            /**
             * Format: uuid
             * @description The rule that is changed.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
             */
            rule_id?: string;
        };
        /** @description A rule. */
        Rule: components["schemas"]["RuleInput"] & {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
             */
            id: string;
            /**
             * @description The rule acts without a click.
             * @example false
             */
            automatic: boolean;
            /**
             * @description Only while the rule is held: the mails that wait for your answer.
             * @example 1200
             */
            held_count?: number;
        };
        /** @description What a rule would have done in the last 7 days. */
        RuleEffect: {
            /**
             * @description Mails the rule decides.
             * @example 120
             */
            matches: number;
            /** @description The newest 100 of them. */
            items: components["schemas"]["PreviewMessage"][];
        };
        /** @description A browser that gets notifications. */
        PushSubscription: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
             */
            id: string;
            /**
             * @description The browser and its system.
             * @example Firefox, Linux
             */
            label: string;
            /**
             * @description The SHA-256 of the endpoint in hex, with which a browser finds its own entry.
             * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
             */
            fingerprint: string;
            /**
             * Format: date-time
             * @description When the browser was added.
             * @example 2026-12-25T08:00:00Z
             */
            created_at: string;
        };
        /** @description The browsers of the person. */
        PushSubscriptionList: {
            /** @description The browsers. */
            items: components["schemas"]["PushSubscription"][];
        };
        /** @description The push subscription as the browser gives it. */
        PushSubscriptionCreate: {
            /**
             * @description An https address at the push service.
             * @example https://push.example.com/send/abc123
             */
            endpoint: string;
            /**
             * @description The public key of the browser, Base64 URL form.
             * @example BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM
             */
            p256dh: string;
            /**
             * @description The secret of the browser, Base64 URL form.
             * @example tBHItJI5svbpez7KI4CCXg
             */
            auth: string;
            /**
             * @description The browser and its system.
             * @example Firefox, Linux
             */
            label: string;
        };
        /** @description The rules in their order. */
        RuleList: {
            /** @description The rules. */
            items: components["schemas"]["Rule"][];
        };
        /** @description The new place. */
        RuleMove: {
            /**
             * @description The place in the list from 0.
             * @example 0
             */
            index: number;
        };
        /** @description A mail a rule matches. */
        PreviewMessage: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
             */
            id: string;
            /**
             * @description The name of the sender.
             * @example Jamie
             */
            sender_name: string;
            /**
             * @description The address of the sender.
             * @example jamie@example.com
             */
            sender_address: string;
            /**
             * @description The subject.
             * @example Invoice 42
             */
            subject: string;
            /**
             * Format: date-time
             * @description When it arrived.
             * @example 2026-12-25T08:00:00Z
             */
            received_at: string;
        };
        /** @description What a rule would match. */
        RulePreview: {
            /**
             * @description Mails that match.
             * @example 12
             */
            matches: number;
            /**
             * @description Those of them that an earlier rule decides.
             * @example 2
             */
            decided_earlier: number;
            /** @description The newest 5 matches. */
            sample: components["schemas"]["PreviewMessage"][];
        };
        /** @description A decision a suggestion rests on. */
        RuleDecision: {
            /**
             * Format: uuid
             * @description The mail.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
             */
            message_id: string;
            /**
             * @description The name of the sender.
             * @example Jamie
             */
            sender_name: string;
            /**
             * @description The address of the sender.
             * @example jamie@example.com
             */
            sender_address: string;
            /**
             * @description The subject.
             * @example Weekly news
             */
            subject: string;
            /**
             * Format: date-time
             * @description When you decided.
             * @example 2026-12-25T08:00:00Z
             */
            decided_at: string;
            action: components["schemas"]["RuleAction"];
        };
        /** @description A rule the decisions point to. */
        RuleSuggestion: {
            /**
             * @description The hash of the conditions and the action.
             * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
             */
            id: string;
            rule: components["schemas"]["RuleCreate"];
            /** @description The 5 latest decisions, the newest first. */
            decisions: components["schemas"]["RuleDecision"][];
        };
        /** @description The suggestions. */
        RuleSuggestionList: {
            /** @description The suggestions. */
            items: components["schemas"]["RuleSuggestion"][];
        };
        /**
         * @description What a scan does.
         * @example running
         * @enum {string}
         */
        ScanState: "running" | "done" | "failed";
        /** @description One reading of the whole inbox. */
        Scan: {
            state: components["schemas"]["ScanState"];
            /**
             * @description Mails that are read.
             * @example 400
             */
            read_count: number;
            /**
             * @description Mails to read.
             * @example 1200
             */
            total_count: number;
            /**
             * Format: date-time
             * @description When it was started.
             * @example 2026-12-25T08:00:00Z
             */
            started_at: string;
            /**
             * Format: date-time
             * @description When it ended.
             * @example 2026-12-25T08:01:00Z
             */
            finished_at?: string;
            /**
             * @description Why it failed.
             * @example connect_failed
             */
            error_code?: string;
        };
        /** @description The scans of a mailbox. Both are left out before the first one. */
        MailboxScan: {
            finished?: components["schemas"]["Scan"];
            current?: components["schemas"]["Scan"];
        };
        /** @description The mails of one address in the inbox, at the time of the scan. */
        Sender: {
            /**
             * Format: uuid
             * @description The id, which changes with the next scan.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
             */
            id: string;
            /**
             * @description The name of the newest mail.
             * @example Weekly News
             */
            sender_name: string;
            /**
             * @description The address in lower case.
             * @example news@example.com
             */
            sender_address: string;
            /**
             * @description Mails in the inbox.
             * @example 120
             */
            total: number;
            /**
             * @description Not read yet.
             * @example 80
             */
            unread: number;
            /**
             * Format: date-time
             * @description The arrival of the oldest mail.
             * @example 2026-01-05T08:00:00Z
             */
            oldest: string;
            /**
             * Format: date-time
             * @description The arrival of the newest mail.
             * @example 2026-12-20T08:00:00Z
             */
            newest: string;
            /**
             * @description A mail names an address to unsubscribe.
             * @example true
             */
            unsubscribable: boolean;
        };
        /** @description A page of senders. */
        SenderPage: {
            /** @description The senders. */
            items: components["schemas"]["Sender"][];
            /**
             * @description Left out on the last page.
             * @example MTIsMDE5NDVjNmUtN2IzYS03YzFlLTlkMmYtMWEyYjNjNGQ1ZTcy
             */
            next_cursor?: string;
        };
        /** @description The addresses a mail names to unsubscribe. Both can be left out. */
        Unsubscribe: {
            /**
             * @description An https address.
             * @example https://news.example.com/unsubscribe?u=1
             */
            web_url?: string;
            /**
             * @description A mailto address.
             * @example mailto:leave@news.example.com
             */
            mail_url?: string;
        };
        /**
         * @description What a cleanup does. delete moves the mails to the trash.
         * @example delete
         * @enum {string}
         */
        CleanupKind: "archive" | "move" | "mark_read" | "delete";
        /**
         * @description Only a click turns a preview into running.
         * @example running
         * @enum {string}
         */
        CleanupState: "preview" | "running" | "done" | "failed" | "stopped";
        /** @description Which mails and what happens to them. One of sender_id and older_than is required. With both, both must match. */
        CleanupCreate: {
            kind: components["schemas"]["CleanupKind"];
            /**
             * @description Required for move and only for move.
             * @example Invoices
             */
            target_folder?: string;
            /**
             * Format: uuid
             * @description A sender of the list.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
             */
            sender_id?: string;
            /**
             * Format: date
             * @description Arrived before the start of this day in the time zone of the person.
             * @example 2026-09-01
             */
            older_than?: string;
        };
        /** @description One mail of a preview. It is read from the server and not stored. */
        CleanupSample: {
            /**
             * @description The name of the sender.
             * @example Weekly News
             */
            sender_name: string;
            /**
             * @description The address of the sender.
             * @example news@example.com
             */
            sender_address: string;
            /**
             * @description The subject.
             * @example Issue 42
             */
            subject: string;
            /**
             * Format: date-time
             * @description When it arrived.
             * @example 2026-08-25T08:00:00Z
             */
            received_at: string;
        };
        /** @description A cleanup of an inbox. */
        Cleanup: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
             */
            id: string;
            kind: components["schemas"]["CleanupKind"];
            /**
             * @description Where the mails go.
             * @example Trash
             */
            target_folder?: string;
            /**
             * @description The chosen sender.
             * @example news@example.com
             */
            sender_address?: string;
            /**
             * Format: date
             * @description The chosen date.
             * @example 2026-09-01
             */
            older_than?: string;
            state: components["schemas"]["CleanupState"];
            /**
             * @description The counted mails.
             * @example 120
             */
            total_count: number;
            /**
             * @description Mails that are done.
             * @example 100
             */
            processed_count: number;
            /**
             * @description Of those, mails that had left the inbox before.
             * @example 2
             */
            skipped_count: number;
            /**
             * Format: date-time
             * @description When the preview was made.
             * @example 2026-12-25T08:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @description When it ended.
             * @example 2026-12-25T08:01:00Z
             */
            finished_at?: string;
            /**
             * @description Why it failed.
             * @example scan_needed
             */
            error_code?: string;
            /** @description Up to ten of the newest mails, only in the answer to a new preview. */
            sample?: components["schemas"]["CleanupSample"][];
        };
        /** @description The last cleanups of a mailbox. */
        CleanupList: {
            /** @description The cleanups, the newest first. */
            items: components["schemas"]["Cleanup"][];
        };
        /** @description Which inbox the rule is applied to. */
        RuleRunCreate: {
            /**
             * Format: uuid
             * @description The mailbox of the rule, or any for a rule of all.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
             */
            mailbox_id: string;
        };
        /**
         * @description Only a click turns preview into running. A count of nothing is done.
         * @example preview
         * @enum {string}
         */
        RuleRunState: "counting" | "preview" | "running" | "done" | "stopped" | "failed";
        /**
         * @description The undo of a run.
         * @example done
         * @enum {string}
         */
        RuleRunUndoState: "running" | "done" | "failed";
        /** @description A rule applied once to an inbox. */
        RuleRun: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
             */
            id: string;
            /**
             * Format: uuid
             * @description The mailbox.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
             */
            mailbox_id: string;
            /**
             * Format: uuid
             * @description Left out for a deleted rule.
             * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
             */
            rule_id?: string;
            kind: components["schemas"]["ActionKind"];
            /**
             * @description Where the mails go.
             * @example GitHub
             */
            target_folder?: string;
            /**
             * @description The mails are also marked as read.
             * @example false
             */
            also_mark_read: boolean;
            state: components["schemas"]["RuleRunState"];
            /**
             * @description Mails read while counting.
             * @example 400
             */
            read_count: number;
            /**
             * @description Mails to read while counting.
             * @example 1200
             */
            inbox_count: number;
            /**
             * @description The counted mails.
             * @example 320
             */
            total_count: number;
            /**
             * @description Mails that are done.
             * @example 100
             */
            processed_count: number;
            /**
             * @description Of those, mails that had left the inbox or were read before.
             * @example 2
             */
            skipped_count: number;
            undo_state?: components["schemas"]["RuleRunUndoState"];
            /**
             * @description Mails that are back.
             * @example 0
             */
            undone_count: number;
            /**
             * @description Mails the undo did not find.
             * @example 0
             */
            lost_count: number;
            /**
             * @description Mails an undo puts back, also those whose change was begun and not confirmed by the server.
             * @example 100
             */
            undoable_count: number;
            /**
             * Format: date-time
             * @description When the count was started.
             * @example 2026-12-25T08:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @description When it ended.
             * @example 2026-12-25T08:01:00Z
             */
            finished_at?: string;
            /**
             * @description Why it or its undo failed.
             * @example run_outdated
             */
            error_code?: string;
        };
        /** @description The last runs. */
        RuleRunList: {
            /** @description The runs, the newest first. */
            items: components["schemas"]["RuleRun"][];
        };
        /** @description Some mails of a run. */
        RuleRunSample: {
            /** @description The newest first. */
            items: components["schemas"]["CleanupSample"][];
        };
        /** @description What the reply shall say. */
        ReplyProposalCreate: {
            /**
             * @description A note for the model.
             * @example Accept, but at 15:00.
             */
            note?: string;
        };
        /** @description A proposed reply. Only the text comes from the model. */
        ReplyProposal: {
            /**
             * @description Plain text to edit.
             * @example Hello, Thursday suits me.
             */
            text: string;
            /**
             * @description The name of the recipient.
             * @example Jamie
             */
            recipient_name?: string;
            /**
             * @description Where a draft goes.
             * @example jamie@example.com
             */
            recipient_address: string;
            /**
             * @description The recipient is another address than the sender's.
             * @example false
             */
            recipient_differs: boolean;
            /**
             * @description The subject of the draft.
             * @example Re: Lunch next week
             */
            subject: string;
        };
        /** @description The text of a draft. */
        DraftCreate: {
            /**
             * @description Plain text.
             * @example Hello, Thursday suits me.
             */
            text: string;
        };
        /** @description A saved draft. */
        Draft: {
            /**
             * @description The folder it is in.
             * @example Drafts
             */
            folder: string;
        };
    };
    responses: {
        /** @description Why the request failed. */
        Problem: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        /**
         * @description The mailbox.
         * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
         */
        MailboxID: string;
        /**
         * @description The message.
         * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
         */
        MessageID: string;
        /**
         * @description The cleanup.
         * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
         */
        CleanupID: string;
        /**
         * @description The rule.
         * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
         */
        RuleID: string;
        /**
         * @description The run of a rule.
         * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
         */
        RunID: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The person. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Me"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    deleteMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Everything is deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    updateMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MeUpdate"];
            };
        };
        responses: {
            /** @description The person after the change. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Me"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listMailboxes: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The mailboxes. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MailboxList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createMailbox: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MailboxCreate"];
            };
        };
        responses: {
            /** @description The mailbox is connected. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Mailbox"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getMailbox: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The mailbox. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Mailbox"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    deleteMailbox: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Removed. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    updateMailbox: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MailboxUpdate"];
            };
        };
        responses: {
            /** @description The mailbox after the change. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Mailbox"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    syncMailbox: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The mailbox is due. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    listFolders: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The folders. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FolderList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createFolder: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["FolderCreate"];
            };
        };
        responses: {
            /** @description The folder is there. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Folder"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getScan: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The scans. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MailboxScan"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    startScan: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The scan. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Scan"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    stopScan: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No scan runs. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    listSenders: {
        parameters: {
            query?: {
                /**
                 * @description The most senders of one answer.
                 * @example 50
                 */
                limit?: number;
                /**
                 * @description The next_cursor of the answer before.
                 * @example MTIsMDE5NDVjNmUtN2IzYS03YzFlLTlkMmYtMWEyYjNjNGQ1ZTcy
                 */
                cursor?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of senders. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SenderPage"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getUnsubscribe: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of a sender of the list.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                sender_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The addresses the mail names. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Unsubscribe"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listCleanups: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The cleanups. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CleanupList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createCleanup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id: components["parameters"]["MailboxID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CleanupCreate"];
            };
        };
        responses: {
            /** @description The preview. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Cleanup"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    confirmCleanup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The cleanup.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
                 */
                cleanup_id: components["parameters"]["CleanupID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The cleanup. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Cleanup"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    stopCleanup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The cleanup.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
                 */
                cleanup_id: components["parameters"]["CleanupID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The cleanup. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Cleanup"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getDay: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The day.
                 * @example 2026-12-25
                 */
                date: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The day. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Day"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listMessages: {
        parameters: {
            query: {
                /**
                 * @description The day.
                 * @example 2026-12-25
                 */
                date: string;
                /** @description A group of the day. */
                category?: components["schemas"]["Group"];
                /**
                 * @description The List-Id of a list.
                 * @example project.example.github.com
                 */
                list_id?: string;
                /**
                 * @description Only mail that this rule changed, or tries to change, without a click. deleted stands for the rules that are deleted.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                automatic_by?: string;
                /**
                 * @description Only this mailbox.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e6f
                 */
                mailbox_id?: string;
                /**
                 * @description The most messages of one answer.
                 * @example 50
                 */
                limit?: number;
                /**
                 * @description The next_cursor of the answer before.
                 * @example MTc5ODE5MjgwMDAwMDAwMCww
                 */
                cursor?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description A page of messages. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessagePage"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getMessage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The message. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Message"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getMessageContent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The text. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Content"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    proposeReply: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReplyProposalCreate"];
            };
        };
        responses: {
            /** @description The proposal. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReplyProposal"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createDraft: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["DraftCreate"];
            };
        };
        responses: {
            /** @description The draft is in the folder. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Draft"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createAction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The message.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e70
                 */
                message_id: components["parameters"]["MessageID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ActionCreate"];
            };
        };
        responses: {
            /** @description The action is confirmed. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Action"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createActions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ActionsCreate"];
            };
        };
        responses: {
            /** @description One result per message. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ResultList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    confirmActions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ActionIDs"];
            };
        };
        responses: {
            /** @description One result per id. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ResultList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    dismissActions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ActionIDs"];
            };
        };
        responses: {
            /** @description One result per id. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ResultList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    undoActions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ActionIDs"];
            };
        };
        responses: {
            /** @description One result per id. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ResultList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listRules: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The rules. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RuleCreate"];
            };
        };
        responses: {
            /** @description The rule. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Rule"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    previewRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RulePreviewRequest"];
            };
        };
        responses: {
            /** @description The numbers and the newest matches. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RulePreview"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    updateRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RuleInput"];
            };
        };
        responses: {
            /** @description The rule after the change. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Rule"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    deleteRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    moveRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RuleMove"];
            };
        };
        responses: {
            /** @description The rules in their new order. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    previewRuleSwitch: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The number and the newest mails. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleEffect"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    switchRuleOn: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The rule. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Rule"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    switchRuleOff: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The rule. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Rule"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    continueRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The rule. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Rule"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createRuleRun: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e72
                 */
                rule_id: components["parameters"]["RuleID"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RuleRunCreate"];
            };
        };
        responses: {
            /** @description The run, which counts. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleRun"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listRuleRuns: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The runs. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleRunList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getRuleRunSample: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The mails. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleRunSample"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    confirmRuleRun: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The run. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleRun"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    stopRuleRun: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The run. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleRun"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    undoRuleRun: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The run of a rule.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e74
                 */
                run_id: components["parameters"]["RunID"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The run. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleRun"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listRuleSuggestions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The suggestions, the newest decision first. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RuleSuggestionList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    dismissRuleSuggestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the suggestion.
                 * @example 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
                 */
                suggestion_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The rule is not suggested again. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    listPushSubscriptions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The browsers, the oldest first. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushSubscriptionList"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createPushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PushSubscriptionCreate"];
            };
        };
        responses: {
            /** @description The entry of the browser. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushSubscription"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    deletePushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the entry.
                 * @example 01945c6e-7b3a-7c1e-9d2f-1a2b3c4d5e73
                 */
                subscription_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Deleted. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    startSignIn: {
        parameters: {
            query?: {
                /** @description The language of the sign-in. */
                locale?: components["schemas"]["Locale"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the provider. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    finishSignIn: {
        parameters: {
            query?: {
                /**
                 * @description The state of the sign-in.
                 * @example 8f0c
                 */
                state?: string;
                /**
                 * @description The code of the provider.
                 * @example 4a1b
                 */
                code?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the web app. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    signOut: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Signed out. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    streamEvents: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The stream. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "text/event-stream": string;
                };
            };
            default: components["responses"]["Problem"];
        };
    };
}
