(comment) @comment
(string) @string
(number) @number
(boolean) @constant.builtin
(nothing) @constant.builtin
(keyword) @keyword

(function_definition name: (identifier) @function)
(call_expression function: (identifier) @function.call)
(call_expression function: (member_expression) @function.call)
(variable_declaration name: (identifier) @variable)