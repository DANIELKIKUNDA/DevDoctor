// DevDoctor pilot T18. Use JDK 21 source-file mode on this trusted file only.
// The candidate is parsed, never compiled, loaded, built or run.
import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import java.util.stream.Stream;
import javax.tools.*;

class JavaImports {
    record Type(String name, String file, String role) {}
    record Edge(String file, long line, String from, String target, boolean simple) {}
    private static String role(String pkg) {
        String[] parts = pkg.split("\\.");
        String r = parts[parts.length-1];
        return Set.of("controller","service","repository").contains(r) ? r : "?";
    }
    private static void emit(String kind, String file, long line, String name) {
        System.out.printf("%s\t%s\t%d\t%s%n",kind,file.replaceAll("\\p{Cntrl}","?"),line,name);
    }
    static int scan(Path root) throws IOException {
        JavaCompiler compiler = ToolProvider.getSystemJavaCompiler();
        if (compiler == null || Runtime.version().feature() != 21 || !Files.isDirectory(root,LinkOption.NOFOLLOW_LINKS)) return 14;
        var paths = new ArrayList<Path>();
        long bytes = 0;
        try (Stream<Path> walk = Files.walk(root)) {
            var it = walk.iterator();
            while (it.hasNext()) {
                Path f = it.next();
                if (Files.isSymbolicLink(f)) return 14;
                if (!f.toString().endsWith(".java")) continue;
                if (!Files.isRegularFile(f) || paths.size() >= 2000 || (bytes += Files.size(f)) > 16*1024*1024) return 14;
                paths.add(f);
            }
        }
        if (paths.isEmpty()) return 14;
        Collections.sort(paths);
        var diagnostics = new DiagnosticCollector<JavaFileObject>();
        var types = new TreeMap<String,List<Type>>();
        var edges = new ArrayList<Edge>();
        boolean partial = false, blocked = false;
        try (var files = compiler.getStandardFileManager(diagnostics, Locale.ROOT, StandardCharsets.UTF_8)) {
            var task = (JavacTask)compiler.getTask(null,files,diagnostics,
                List.of("-proc:none","-source","21"),null,files.getJavaFileObjectsFromPaths(paths));
            var positions = Trees.instance(task).getSourcePositions();
            for (CompilationUnitTree unit : task.parse()) {
                String file = root.relativize(Path.of(unit.getSourceFile().toUri())).toString().replace('\\','/');
                String pkg = Objects.toString(unit.getPackageName(),"");
                String source = role(pkg);
                if (source.equals("?") || unit.getModule()!=null) {
                    emit("UNKNOWN_ROLE",file,1,pkg);
                    partial = true;
                }
                for (Tree decl : unit.getTypeDecls()) {
                    if (decl instanceof ClassTree type) {
                        String key = pkg + "." + type.getSimpleName();
                        types.computeIfAbsent(key,x -> new ArrayList<>()).add(new Type(key,file,source));
                    }
                }
                for (ImportTree imp : unit.getImports()) {
                    long pos = positions.getStartPosition(unit,imp);
                    String name = imp.getQualifiedIdentifier().toString();
                    edges.add(new Edge(file,unit.getLineMap().getLineNumber(pos),source,name,
                        !imp.isStatic() && !name.endsWith(".*")));
                }
            }
        }
        for (var d : diagnostics.getDiagnostics()) {
            if (d.getKind() == Diagnostic.Kind.ERROR) {
                emit("PARSE_ERROR","-",d.getLineNumber(),d.getCode());
                return 14;
            }
        }
        for (var entry : types.entrySet()) {
            if (entry.getValue().size()>1) {
                emit("DUPLICATE","-",0,entry.getKey());
                partial = true;
            }
        }
        for (var edge : edges) {
            var hits = types.getOrDefault(edge.target,List.of());
            String state;
            if (!edge.simple || hits.isEmpty()) state="UNRESOLVED";
            else if (hits.size()>1) state="AMBIGUOUS";
            else if (edge.from.equals("?") || hits.getFirst().role.equals("?")) state="UNKNOWN_ROLE";
            else if (edge.from.equals("controller") && hits.getFirst().role.equals("repository")) state="FORBIDDEN";
            else state="LINKED";
            emit(state,edge.file,edge.line,edge.target);
            if (state.equals("FORBIDDEN")) blocked = true;
            else if (!state.equals("LINKED")) partial = true;
        }
        System.out.println("FILES\t"+paths.size()+"\tIMPORTS\t"+edges.size()+"\tPARTIAL\t"+partial);
        return blocked ? 10 : partial || types.isEmpty() ? 14 : 0;
    }
    public static void main(String[] args) throws Exception {
        System.exit(args.length == 1 ? scan(Path.of(args[0]).toAbsolutePath().normalize()) : 2);
    }
}
