# Lesson Specification v2 design notes

- The Action Set is authoritative for normal lesson ordering. `normal_actions[].sequence` defines the authored order.
- Teaching Action fixtures retain `sequence` for runtime compatibility. Every normal Action Set entry must use the same sequence as its referenced fixture.
- Adaptive alternatives are separate from normal sequencing. Their `sequence` metadata is retained for runtime compatibility, but they are selected by `decision`, not by normal lesson order.
- `objectives` express pedagogical relevance only. An action association does not automatically demonstrate objective mastery. An adaptive action may have no objective association when it only supports the teaching process.
- Mastery rule IDs, such as `equality_same_value`, identify intended rules. They are not executable by themselves; runtime detection and evaluation remain separate implementation concerns.
- Documented rule and evidence pairings:
  - `equality_same_value` requires `same_value_explanation`.
  - `same_operation_balance` requires `same_operation_explanation`.
  - `numeric_solution` requires `numeric_solution`.
  - `substitution_check` requires `substitution_verification`.
- `teaching_strategy` and `adaptation_freedom` are independent settings. `prescriptive` does not disable adaptation.
- Fixture references are basenames under `contracts/examples`; path separators and traversal are rejected.
