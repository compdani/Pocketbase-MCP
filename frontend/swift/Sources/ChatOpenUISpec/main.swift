import PBMCPChatOpenUI

let library = CommandLine.arguments.contains("--source-links") ? ChatOpenUI.withSourceLinks : ChatOpenUI.library
print(library.specJSON)
