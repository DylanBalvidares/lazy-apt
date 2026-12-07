package apt

import "lazy-apt/internal/execx"

// CommandRunner isolates system processes from parsers and business rules.
type CommandRunner = execx.Runner
