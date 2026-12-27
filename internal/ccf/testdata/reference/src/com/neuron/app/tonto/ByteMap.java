package com.neuron.app.tonto;

import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.TreeMap;

/**
 * Prints each record that Tonto read, with its fields at their file offsets,
 * from Tonto's own field tables. Reports every byte that no record covers.
 * With a second argument, also re-encodes the file with Tonto to that path.
 */
public class ByteMap
{
	public static void main(String args[]) throws Exception
	{
		byte file[] = Files.readAllBytes(Paths.get(args[0]));
		CCF ccf = new CCF();
		ccf.load(args[0]);
		TreeMap<Integer, String> text = new TreeMap<>();
		TreeMap<Integer, Integer> size = new TreeMap<>();
		for (CCFNode n : ccf.getLastNodeState().getOrderedNodes())
		{
			boolean inline = n instanceof CCFAction || n instanceof CCFChild;
			int start = n.getFilePosition();
			int pos = start;
			StringBuilder s = new StringBuilder();
			String table[][] = n.getDecodeTable();
			for (int k = 0; k < table.length; k++)
			{
				String f[] = table[k];
				s.append(String.format("  %6d 0x%05x +%-3d %-2s %-14s", pos, pos, pos - start, f[0], f[1]));
				if (f[0].equals("Z+")) { s.append(" inline records follow\n"); break; }
				if (f[0].equals("Z1")) { s.append(" inline records follow\n"); break; }
				if (f[0].equals("B+")) { int len = ((byte[])n.get(f[1])).length; s.append(' ').append(len).append(" bytes\n"); pos += len; continue; }
				int len = n.getFieldLen(table, k);
				s.append(' ');
				for (int i = 0; i < len; i++) { s.append(String.format("%02x", file[pos + i])); }
				s.append('\n');
				if (f[0].equals("S*") || f[1].equals("namePos"))
				{
					int p = Util.getInt(file, pos) & 0x7fffffff;
					if (p > 0 && p < file.length)
					{
						int l = file[p] & 0xff;
						size.put(p, l + 1);
						text.put(p, "String \"" + new String(file, p + 1, l, "ISO-8859-1") + "\"\n");
					}
				}
				pos += len;
			}
			text.put(start, n.cname().substring(3) + (inline ? " (inline)" : "") + "\n" + s);
			size.put(start, pos - start);
		}
		int crc = ccf.header().crc1Pos;
		text.put(crc, "CRC\n");
		size.put(crc, 2);
		int end = 0;
		int gaps = 0;
		for (int p : text.keySet())
		{
			if (p > end) { gap(file, end, p); gaps += p - end; }
			else if (p < end) { System.out.println("OVERLAP " + p + " < " + end); }
			System.out.printf("%d 0x%05x len=%d %s", p, p, size.get(p), text.get(p));
			end = Math.max(end, p + size.get(p));
		}
		if (end < file.length) { gap(file, end, file.length); gaps += file.length - end; }
		System.out.println("uncovered bytes=" + gaps + " file size=" + file.length);
		if (args.length > 1) { Files.write(Paths.get(args[1]), ccf.encode()); }
	}

	private static void gap(byte file[], int from, int to)
	{
		StringBuilder s = new StringBuilder();
		for (int i = from; i < Math.min(to, from + 32); i++) { s.append(String.format("%02x", file[i])); }
		System.out.printf("%d 0x%05x len=%d UNCOVERED %s%n", from, from, to - from, s);
	}
}
