module.exports = grammar({
  name: 'engo',

  extras: $ => [
    /\s/,
    $.comment,
  ],

  word: $ => $.identifier,

  rules: {
    source_file: $ => repeat($._statement),

    comment: $ => token(seq('#', /.*/)),

    _statement: $ => choice(
      $.use_statement,
      $.variable_declaration,
      $.show_statement,
      $.if_statement,
      $.repeat_statement,
      $.for_each_statement,
      $.function_definition,
      $.return_statement,
      $.try_statement,
      $.raise_statement,
      $.assignment_statement,
      $.expression_statement,
    ),

    statement_end: $ => '.',

    use_statement: $ => seq(
      optional(alias(/[pP][lL][eE][aA][sS][eE]/, $.keyword)),
      alias(/[uU][sS][eE]/, $.keyword),
      $.string,
      optional(seq(alias(/[aA][sS]/, $.keyword), $.identifier)),
      $.statement_end,
    ),

    variable_declaration: $ => seq(
      optional(alias(/[pP][lL][eE][aA][sS][eE]/, $.keyword)),
      choice(
        seq(alias(/[cC][rR][eE][aA][tT][eE]/, $.keyword), alias(/[vV][aA][rR][iI][aA][bB][lL][eE]/, $.keyword)),
        seq(alias(/[mM][aA][kK][eE]/, $.keyword), alias(/[dD][yY][nN][aA][mM][iI][cC]/, $.keyword), alias(/[fF][iI][eE][lL][dD]/, $.keyword)),
      ),
      optional(alias(/([nN][aA][mM][eE][dD]|[cC][aA][lL][lL][eE][dD])/, $.keyword)),
      field('name', $.identifier),
      optional(seq(
        choice(
          seq(alias(/[sS][eE][tT]/, $.keyword), alias(/[tT][oO]/, $.keyword)),
          seq(alias(/[iI][sS]/, $.keyword), alias(/[nN][oO][wW]/, $.keyword)),
        ),
        field('value', $._expression),
      )),
      $.statement_end,
    ),

    assignment_statement: $ => seq(
      optional(alias(/[pP][lL][eE][aA][sS][eE]/, $.keyword)),
      field('target', choice($.identifier, $.index_expression)),
      choice(
        seq(alias(/[iI][sS]/, $.keyword), alias(/[nN][oO][wW]/, $.keyword)),
        seq(alias(/[sS][eE][tT]/, $.keyword), alias(/[tT][oO]/, $.keyword)),
      ),
      field('value', $._expression),
      $.statement_end,
    ),

    show_statement: $ => seq(
      optional(alias(/[pP][lL][eE][aA][sS][eE]/, $.keyword)),
      alias(/[sS][hH][oO][wW]/, $.keyword),
      $._expression,
      $.statement_end,
    ),

    if_statement: $ => seq(
      choice(
        seq(alias(/[cC][hH][eE][cC][kK]/, $.keyword), alias(/[iI][fF]/, $.keyword)),
        seq(alias(/[iI][nN]/, $.keyword), alias(/[cC][aA][sS][eE]/, $.keyword), alias(/[tT][hH][aA][tT]/, $.keyword)),
      ),
      $._expression,
      $.statement_end,
      repeat($._statement),
      repeat(seq(
        alias(/[oO][tT][hH][eE][rR][wW][iI][sS][eE]/, $.keyword),
        alias(/[cC][hH][eE][cC][kK]/, $.keyword),
        alias(/[iI][fF]/, $.keyword),
        $._expression,
        $.statement_end,
        repeat($._statement),
      )),
      optional(seq(
        alias(/[oO][tT][hH][eE][rR][wW][iI][sS][eE]/, $.keyword),
        $.statement_end,
        repeat($._statement),
      )),
      choice(
        seq(alias(/[eE][nN][dD]/, $.keyword), alias(/[cC][hH][eE][cC][kK]/, $.keyword)),
        seq(alias(/[sS][tT][oO][pP]/, $.keyword), alias(/[hH][eE][rR][eE]/, $.keyword)),
      ),
      $.statement_end,
    ),

    repeat_statement: $ => seq(
      alias(/[rR][eE][pP][eE][aA][tT]/, $.keyword),
      alias(/([wW][hH][iI][lL][eE]|[uU][nN][tT][iI][lL])/, $.keyword),
      $._expression,
      $.statement_end,
      repeat($._statement),
      choice(
        seq(alias(/[eE][nN][dD]/, $.keyword), alias(/[rR][eE][pP][eE][aA][tT]/, $.keyword)),
        seq(alias(/[sS][tT][oO][pP]/, $.keyword), alias(/[hH][eE][rR][eE]/, $.keyword)),
      ),
      $.statement_end,
    ),

    for_each_statement: $ => seq(
      alias(/[fF][oO][rR]/, $.keyword),
      alias(/[eE][aA][cC][hH]/, $.keyword),
      $.identifier,
      alias(/[iI][nN]/, $.keyword),
      $._expression,
      $.statement_end,
      repeat($._statement),
      choice(
        seq(alias(/[eE][nN][dD]/, $.keyword), alias(/[eE][aA][cC][hH]/, $.keyword)),
        seq(alias(/[sS][tT][oO][pP]/, $.keyword), alias(/[hH][eE][rR][eE]/, $.keyword)),
      ),
      $.statement_end,
    ),

    function_definition: $ => seq(
      alias(/[dD][eE][fF][iI][nN][eE]/, $.keyword),
      field('name', $.identifier),
      optional(seq(
        alias(/[wW][iI][tT][hH]/, $.keyword),
        $.identifier,
        repeat(seq(alias(/[aA][nN][dD]/, $.keyword), $.identifier)),
      )),
      $.statement_end,
      repeat($._statement),
      choice(
        seq(alias(/[eE][nN][dD]/, $.keyword), alias(/[dD][eE][fF][iI][nN][eE]/, $.keyword)),
        seq(alias(/[sS][tT][oO][pP]/, $.keyword), alias(/[hH][eE][rR][eE]/, $.keyword)),
      ),
      $.statement_end,
    ),

    return_statement: $ => seq(
      alias(/[gG][iI][vV][eE]/, $.keyword),
      alias(/[bB][aA][cC][kK]/, $.keyword),
      optional($._expression),
      $.statement_end,
    ),

    try_statement: $ => seq(
      alias(/[tT][rR][yY]/, $.keyword),
      $.statement_end,
      repeat($._statement),
      alias(/[oO][nN]/, $.keyword),
      alias(/[eE][rR][rR][oO][rR]/, $.keyword),
      optional(seq(alias(/[aA][sS]/, $.keyword), $.identifier)),
      $.statement_end,
      repeat($._statement),
      choice(
        seq(alias(/[eE][nN][dD]/, $.keyword), alias(/[tT][rR][yY]/, $.keyword)),
        seq(alias(/[sS][tT][oO][pP]/, $.keyword), alias(/[hH][eE][rR][eE]/, $.keyword)),
      ),
      $.statement_end,
    ),

    raise_statement: $ => seq(
      alias(/[rR][aA][iI][sS][eE]/, $.keyword),
      $._expression,
      $.statement_end,
    ),

    expression_statement: $ => seq($._expression, $.statement_end),

    _expression: $ => choice(
      $.call_expression,
      $.ask_expression,
      $.binary_expression,
      $.unary_expression,
      $.index_expression,
      $.parenthesized_expression,
      $.list_literal,
      $.map_literal,
      $.number,
      $.string,
      $.boolean,
      $.nothing,
      $.identifier,
    ),

    call_expression: $ => prec.right(5, seq(
      alias(/[cC][aA][lL][lL]/, $.keyword),
      field('function', choice($.identifier, $.member_expression)),
      optional(seq(
        alias(/[wW][iI][tT][hH]/, $.keyword),
        $._expression,
        repeat(seq(alias(/[aA][nN][dD]/, $.keyword), $._expression)),
      )),
    )),

    member_expression: $ => seq($.identifier, '.', $.identifier),

    ask_expression: $ => prec.right(5, seq(
      alias(/[aA][sS][kK]/, $.keyword),
      $._expression,
    )),

    binary_expression: $ => choice(
      prec.left(1, seq($._expression, choice('or', 'and'), $._expression)),
      prec.left(2, seq($._expression, choice('==', '!=', '>', '<', '>=', '<=', 'equals'), $._expression)),
      prec.left(3, seq($._expression, choice('+', '-', 'plus', 'minus'), $._expression)),
      prec.left(4, seq($._expression, choice('*', '/', '%', 'times', 'modulo'), $._expression)),
    ),

    unary_expression: $ => prec(6, seq(choice('-', 'not'), $._expression)),

    index_expression: $ => prec(7, seq($._expression, '[', $._expression, ']')),

    parenthesized_expression: $ => seq('(', $._expression, ')'),

    list_literal: $ => seq('[', optional(seq($._expression, repeat(seq(',', $._expression)), optional(','))), ']'),

    map_literal: $ => seq('{', optional(seq($.map_entry, repeat(seq(',', $.map_entry)), optional(','))), '}'),

    map_entry: $ => seq($._expression, ':', $._expression),

    number: $ => /\d+(\.\d+)?/,

    string: $ => seq('"', repeat(choice(/[^"\\]+/, /\\./)), '"'),

    boolean: $ => choice(/[tT][rR][uU][eE]/, /[fF][aA][lL][sS][eE]/),

    nothing: $ => /[nN][oO][tT][hH][iI][nN][gG]/,

    identifier: $ => /[a-zA-Z_][a-zA-Z0-9_]*/,
  },
});